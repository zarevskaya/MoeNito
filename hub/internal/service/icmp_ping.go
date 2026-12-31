package service

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"
)

// icmpEchoPing envoie un paquet ICMP Echo Request (IPv4) en Go pur (sans binaire externe).
// Tente d'abord une socket SOCK_DGRAM IPPROTO_ICMP (ping non privilégié Linux via ping_group_range),
// puis retombe sur une socket raw ip4:icmp (CAP_NET_RAW / root).
func icmpEchoPing(ctx context.Context, target string, timeout time.Duration) (int64, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	res := &net.Resolver{}
	ips, err := res.LookupIP(ctx, "ip4", target)
	if err != nil || len(ips) == 0 {
		return 0, fmt.Errorf("résolution IPv4 impossible pour %s", target)
	}
	ip4 := ips[0].To4()
	if ip4 == nil {
		return 0, fmt.Errorf("adresse IPv4 invalide pour %s", target)
	}

	var idBuf [2]byte
	_, _ = rand.Read(idBuf[:])
	id := binary.BigEndian.Uint16(idBuf[:])
	const seq uint16 = 1

	pkt := buildICMPEchoRequest(id, seq)

	// 1) Tente d'abord le socket ICMP datagramme non privilégié (Linux)
	if ms, err := icmpPingDatagram(ip4, pkt, seq, timeout); err == nil {
		return ms, nil
	} else if !isPermissionErr(err) {
		return 0, err
	}

	// 2) Fallback raw socket ip4:icmp
	return icmpPingRaw(ctx, ip4.String(), pkt, id, seq, timeout)
}

func buildICMPEchoRequest(id, seq uint16) []byte {
	payload := []byte("moenito-ping")
	pkt := make([]byte, 8+len(payload))
	pkt[0] = 8 // Echo Request
	pkt[1] = 0 // Code 0
	binary.BigEndian.PutUint16(pkt[4:6], id)
	binary.BigEndian.PutUint16(pkt[6:8], seq)
	copy(pkt[8:], payload)
	csum := icmpChecksum(pkt)
	binary.BigEndian.PutUint16(pkt[2:4], csum)
	return pkt
}

func icmpChecksum(data []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(data); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(data[i : i+2]))
	}
	if len(data)%2 == 1 {
		sum += uint32(data[len(data)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

func isPermissionErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EPROTONOSUPPORT)
}

func icmpPingDatagram(ip4 net.IP, pkt []byte, seq uint16, timeout time.Duration) (int64, error) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_ICMP)
	if err != nil {
		return 0, err
	}
	defer syscall.Close(fd)

	tv := syscall.NsecToTimeval(timeout.Nanoseconds())
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_SNDTIMEO, &tv)

	var addr [4]byte
	copy(addr[:], ip4)
	sa := &syscall.SockaddrInet4{Addr: addr}

	start := time.Now()
	if err := syscall.Sendto(fd, pkt, 0, sa); err != nil {
		return 0, err
	}

	buf := make([]byte, 1500)
	n, _, err := syscall.Recvfrom(fd, buf, 0)
	if err != nil {
		return 0, fmt.Errorf("délai ICMP dépassé (%w)", err)
	}
	if n < 8 || buf[0] != 0 || binary.BigEndian.Uint16(buf[6:8]) != seq {
		return 0, errors.New("réponse ICMP inattendue")
	}
	return time.Since(start).Milliseconds(), nil
}

func icmpPingRaw(ctx context.Context, ipStr string, pkt []byte, id, seq uint16, timeout time.Duration) (int64, error) {
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "ip4:icmp", ipStr)
	if err != nil {
		return 0, fmt.Errorf("ICMP indisponible (CAP_NET_RAW ou ping_group_range requis) : %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	start := time.Now()
	if _, err := conn.Write(pkt); err != nil {
		return 0, err
	}
	buf := make([]byte, 1500)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return 0, fmt.Errorf("délai ICMP dépassé : %w", err)
		}
		// Sur Linux, une socket ip4:icmp inclut l'en-tête IPv4 (20+ octets)
		offset := 0
		if n >= 20 && buf[0]>>4 == 4 {
			ihl := int(buf[0]&0x0f) * 4
			if ihl >= 20 && n >= ihl+8 {
				offset = ihl
			}
		}
		if n-offset < 8 {
			continue
		}
		reply := buf[offset:n]
		if reply[0] == 0 && binary.BigEndian.Uint16(reply[4:6]) == id && binary.BigEndian.Uint16(reply[6:8]) == seq {
			return time.Since(start).Milliseconds(), nil
		}
	}
}
