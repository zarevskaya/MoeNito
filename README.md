<p align="center"><img src="web/public/icon.svg" width="84" alt="MoeNito"></p>

<h1 align="center">MoeNito</h1>

<p align="center">
  <a href="https://github.com/zarevskaya/MoeNito/releases"><img src="https://img.shields.io/badge/version-1.2.0-blue" alt="Version 1.2.0"></a>
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED" alt="Docker Compose">
  <img src="https://img.shields.io/badge/Go-1.24-00ADD8" alt="Go 1.24">
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-MIT-lightgrey" alt="Licence MIT"></a>
</p>

**MoeNito** est une application légère et auto-hébergée pour surveiller vos serveurs depuis une interface web moderne (compatible ordinateur, mobile et installable comme application sur smartphone).

Conçue pour un usage personnel ou homelab (**un seul compte administrateur**), elle reste simple à installer, rapide et peu gourmande en ressources.

---

## Aperçu

<p align="center">
  <img src="screenshots/1.png" alt="MoeNito — Tableau de bord multi-serveurs" width="100%">
</p>

| Mises à jour système | Nœuds & Agents |
| :---: | :---: |
| ![Mises à jour système](screenshots/2.png) | ![Nœuds et Agents MoeNito](screenshots/3.png) |
| *Détection et installation des mises à jour OS en 1 clic* | *Gestion du parc de serveurs et déploiement rapide des agents* |

---

## Ce que MoeNito permet de suivre

- **Ressources en temps réel & historique** : CPU, mémoire RAM, disques, débit réseau, charge système, disponibilité **7j / 30j** et temps d’activité (graphiques sur 1h, 24h, 7j et 30j).
- **Organisation des serveurs** : notes, tags, mode **maintenance (silence)** temporaire pour suspendre les alertes pendant une intervention, et indicateur lorsqu’un agent a une mise à jour disponible.
- **Conteneurs Docker** : liste des conteneurs, état, santé, consommation CPU et RAM (avec exclusions configurables par serveur).
- **Sondes HTTP & SSL** : surveillez la disponibilité, le temps de réponse et la date d’expiration des certificats TLS de vos services web, avec historique visuel et test en 1 clic.
- **Mises à jour du système (optionnel)** : détection des paquets à mettre à jour, lancement des mises à jour en 1 clic, nettoyage et redémarrage guidé si nécessaire.
- **Sécurité & réseau (optionnel)** : détection du pare-feu (UFW, firewalld, nftables, iptables), analyse des ports ouverts et de leur niveau de risque, état et configuration simplifiée de **Fail2ban**.
- **Santé matérielle & diagnostic (optionnel)** : températures CPU/matériel, état SMART des disques, Top 5 des processus (CPU/RAM) et état des services système clés.
- **Logs système par serveur** : consultation à la demande par catégories (*Erreurs*, *Système*, *Sécurité*, *Paquets*, *Services*), filtres, recherche, mode **Live (3s)**, export `.log` et support `/var/log` + `journalctl`.
- **Alertes & notifications** : gestion simple par **serveur** et par **sonde HTTP/SSL** avec interrupteurs ON/OFF (CPU, RAM, disque, température, hors ligne, Docker, MAJ sécurité, Fail2ban, coupure/latence/SSL des sondes), copie sur tous les serveurs, sévérité, historique et envoi vers **Gotify**, **ntfy**, **Discord**, **Telegram** ou **Webhook**.
- **Sécurité du compte & sauvegardes** : code d’installation unique au premier lancement, double authentification (2FA + codes de secours), sauvegarde/restauration chiffrée de la configuration (`.moenito`) et sauvegardes SQLite automatiques quotidiennes (7 jours).

> Tous les modules avancés (Sécurité, Températures/SMART, Processus, Services) peuvent être activés ou masqués individuellement dans **Paramètres**.

---

## Comment ça fonctionne (Architecture)

MoeNito repose sur deux éléments légers :

- **Le Hub** : c’est le cœur de l’application (interface web + stockage des données). Tout est regroupé dans un seul conteneur avec sa propre base de données intégrée (SQLite) — **aucune base de données externe à installer**. Les anciennes mesures sont automatiquement condensées pour garder l’application légère et rapide dans le temps.
- **L’Agent** : un tout petit programme à installer sur chaque machine que vous souhaitez surveiller. Il envoie ses mesures directement vers le Hub : **vous n’avez aucun port entrant à ouvrir** sur vos serveurs distants.

---

## Démarrage rapide

1. Créez un dossier, téléchargez les fichiers de configuration et générez votre clé de chiffrement :
   ```bash
   mkdir -p moenito && cd moenito
   curl -fsSLO https://raw.githubusercontent.com/zarevskaya/MoeNito/main/docker-compose.yml
   curl -fsSLO https://raw.githubusercontent.com/zarevskaya/MoeNito/main/.env.example
   cp .env.example .env
   sed -i "s|^MOENITO_SECRET_KEY=.*|MOENITO_SECRET_KEY=$(openssl rand -hex 32)|" .env
   ```
2. Téléchargez l’image, démarrez le **Hub** et récupérez le code d’installation dans les logs :
   ```bash
   docker compose pull && docker compose up -d
   docker compose logs hub | grep setup_code
   ```
3. Ouvrez `http://<IP-du-serveur>:8090` dans votre navigateur, saisissez le code d’installation et créez votre compte administrateur.
4. *(Optionnel)* Pour surveiller également la machine qui héberge le Hub :
   - Allez dans **Nœuds**, créez un serveur (ex. `Local`) et copiez le token généré.
   - Ajoutez-le dans `.env` (avec `COMPOSE_PROFILES=agent` pour que les futurs redémarrages incluent toujours l’agent) puis lancez l’agent local :
     ```bash
     sed -i "s|^MOENITO_AGENT_TOKEN=.*|MOENITO_AGENT_TOKEN=mnt_votre_token|" .env
     echo "COMPOSE_PROFILES=agent" >> .env
     docker compose pull && docker compose up -d
     ```

---

## Mettre à jour

Depuis le dossier du Hub (ou de l’Agent) :

```bash
docker compose pull && docker compose up -d
```

Vos réglages (`.env`) et vos données sont conservés. *(Si vous utilisez l’agent local avec le Hub sans `COMPOSE_PROFILES=agent` dans `.env`, ajoutez `--profile agent` aux deux commandes.)*

---

## Déployer un Agent sur un serveur externe

Tout est préparé automatiquement depuis l’interface web du Hub :

1. Dans MoeNito, ouvrez l’onglet **Nœuds**, donnez un nom au serveur et cliquez sur **Générer un agent**.
2. Cliquez sur **Copier `docker-compose.yml`** : le fichier est déjà prêt avec l’adresse de votre Hub et un jeton unique dédié à ce serveur.
3. Sur le serveur à surveiller, créez un dossier, collez le fichier copié, puis démarrez l’agent :
   ```bash
   mkdir -p moenito-agent && cd moenito-agent
   nano docker-compose.yml   # collez le contenu copié depuis MoeNito
   docker compose pull && docker compose up -d
   ```
4. Le serveur apparaît automatiquement **En ligne** sur votre tableau de bord au bout de quelques secondes.

---

## Activer les mises à jour OS, Fail2ban, SMART et `journalctl` (optionnel)

Par sécurité, le conteneur Agent fonctionne en lecture seule et ne peut pas modifier votre serveur.  
Si vous souhaitez lancer les mises à jour du système, configurer Fail2ban depuis l’interface, lire la santé SMART des disques ou consulter les journaux `systemd-journald` (`journalctl` sur Debian 12/13 sans `rsyslog`), installez ou mettez à jour le petit service compagnon (`moenito-updater`) sur le serveur concerné :

```bash
curl -fsSL http://<IP-du-Hub>:8090/install-updater.sh | sudo sh
```

Ce service n’autorise qu’une courte liste d’actions fixes (mises à jour `apt`, redémarrage, configuration Fail2ban, lecture SMART, lecture `journalctl`) et bloque toute autre commande.  
Vérifiez que votre `docker-compose.yml` d’agent contient bien le volume `- /run/moenito:/run/moenito` (déjà inclus par défaut), puis redémarrez l’agent (`docker compose up -d`).

---

## Option avancée : isoler l’accès Docker avec `docker-socket-proxy`

Par défaut, l’agent lit l’état de vos conteneurs via `/var/run/docker.sock`. Si vous souhaitez renforcer encore l’isolation de Docker sur un serveur sensible, vous pouvez intercaler un proxy qui bloque toute écriture (`POST=0`) et n’autorise que la lecture des conteneurs :

```yaml
name: moenito-agent

services:
  docker-socket-proxy:
    image: tecnativa/docker-socket-proxy:0.3.0
    container_name: moenito-socket-proxy
    restart: unless-stopped
    tmpfs:
      - /run
      - /tmp
    environment:
      CONTAINERS: "1"
      POST: "0"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    networks:
      - moenito-agent-net

  agent:
    image: ghcr.io/zarevskaya/moenito-agent:latest
    container_name: moenito-agent
    restart: unless-stopped
    read_only: true
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
    depends_on:
      - docker-socket-proxy
    environment:
      MOENITO_HUB_URL: wss://votre-hub.exemple.fr/ws/agent
      MOENITO_AGENT_TOKEN: mnt_votre_token
      MOENITO_DOCKER_HOST: tcp://docker-socket-proxy:2375
      HOST_PROC: /host/proc
      HOST_SYS: /host/sys
    volumes:
      - /:/host/root:ro,rslave
      - /proc:/host/proc:ro
      - /sys:/host/sys:ro
    networks:
      - moenito-agent-net

networks:
  moenito-agent-net:
    driver: bridge
```

> **Astuce** : si Docker n’est pas installé sur une machine surveillée, indiquez simplement `MOENITO_DISABLE_DOCKER: "true"` et retirez la ligne `/var/run/docker.sock`.

---

## Sécurité

MoeNito est conçu pour rester simple tout en protégeant votre infrastructure :

- **Authentification & 2FA** : l’interface est protégée par un compte administrateur unique et vous pouvez activer la double authentification (2FA par application d’authentification) dans **Paramètres**.
- **Chiffrement des secrets** : vos jetons de notification (Gotify, Webhook…) sont chiffrés en base grâce à la clé `MOENITO_SECRET_KEY` configurée dans `.env`.
- **Sauvegardes chiffrées (`.moenito`)** : l’export de configuration est obligatoirement chiffré par mot de passe (**AES-256-GCM + Argon2id**) et permet de restaurer à l’identique vos serveurs (avec reconnexion automatique des agents), règles d’alerte, réglages et secrets de canaux.
- **Agent en lecture seule** : le conteneur Agent fonctionne sans privilèges (`read_only`, `cap_drop: ALL`) et ne peut pas modifier votre serveur. Chaque agent dispose de son propre jeton unique pour communiquer avec le Hub.
- **Service compagnon `moenito-updater` encadré** : s’il est installé pour les mises à jour système, Fail2ban, SMART ou `journalctl`, il n’autorise qu’une liste stricte d’actions prédéfinies (mises à jour `apt`, redémarrage, configuration Fail2ban, lecture SMART, lecture `journalctl`) et refuse toute autre commande.

---

## Développement & Tests

```bash
make test-go      # Lance les tests unitaires Go (shared, agent, hub)
make build        # Compile l'interface web PWA, le Hub et l'Agent
```
