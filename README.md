# MoeNito

Système de monitoring serveur auto-hébergé léger, mono-utilisateur, composé d’un **Hub** Go + React/PWA (embarqué via `go:embed`) et d’un **Agent** Go statique minimaliste.

## Architecture

- **`shared/`** : contrats métier (`model`) et protocole JSON versionné `v1` (`protocol`) extensibles (`capabilities`, `extensions`).
- **`agent/`** : binaire statique Go (`gopsutil` + client Docker lecture seule compatible `docker-socket-proxy`), connexion WebSocket sortante (`WSS`) vers le Hub.
- **`hub/`** : API REST (`chi`), SQLite pur Go en mode **WAL** (`modernc.org/sqlite`), migrations embarquées, authentification mono-utilisateur (`argon2id` + sessions `HttpOnly`), SSE temps réel, downsampling automatique (`24h` brut → `7j` 5m → `30j` 1h), moteur d’alertes et **Event Bus** découplé (`Notifier` prêt pour Gotify/Webhooks).
- **`web/`** : React + TypeScript + Vite + Tailwind CSS + Recharts + **PWA** (`vite-plugin-pwa`), mobile-first, thème sombre par défaut.

## Démarrage rapide (Docker Compose · GHCR)

1. Créez le dossier, téléchargez `docker-compose.yml` et `.env.example`, puis générez votre clé secrète `MOENITO_SECRET_KEY` :
   ```bash
   mkdir -p moenito && cd moenito
   curl -fsSLO https://raw.githubusercontent.com/zarevskaya/MoeNito/main/docker-compose.yml
   curl -fsSLO https://raw.githubusercontent.com/zarevskaya/MoeNito/main/.env.example
   cp .env.example .env
   sed -i "s|^MOENITO_SECRET_KEY=.*|MOENITO_SECRET_KEY=$(openssl rand -hex 32)|" .env
   ```
2. Téléchargez l’image et démarrez le **Hub** :
   ```bash
   docker compose pull && docker compose up -d
   ```
3. Ouvrez `http://<IP-du-serveur>:8090`, créez votre compte administrateur unique, puis allez dans **Nœuds** pour générer un agent et copier son `docker-compose.yml` pré-rempli.
4. *(Optionnel)* Pour surveiller aussi la machine locale où tourne le Hub, ajoutez le token généré dans `.env` puis lancez le profil agent :
   ```bash
   sed -i "s|^MOENITO_AGENT_TOKEN=.*|MOENITO_AGENT_TOKEN=mnt_votre_token|" .env
   docker compose --profile agent pull && docker compose --profile agent up -d
   ```

## Déployer un Agent sur un serveur externe (VPS, NAS, Raspberry Pi…)

Tout est généré automatiquement depuis l’interface web du Hub — vous n’avez rien à cloner :

1. Dans MoeNito, ouvrez l’onglet **Nœuds**, saisissez le nom du serveur (ex. `VPS-Prod`) et cliquez sur **Générer un agent**.
2. Cliquez sur **Copier `docker-compose.yml`** : le fichier est déjà pré-rempli avec l’adresse de votre Hub (`MOENITO_HUB_URL`) et le token unique (`MOENITO_AGENT_TOKEN`, affiché une seule fois et stocké haché côté Hub).
3. Sur le serveur externe, créez un dossier, collez le contenu copié, puis démarrez l’agent :
   ```bash
   mkdir -p moenito-agent && cd moenito-agent
   nano docker-compose.yml   # collez le docker-compose.yml copié depuis MoeNito
   docker compose pull && docker compose up -d
   ```
4. **Aucun port entrant n’est à ouvrir** sur le serveur surveillé : l’agent établit une connexion WebSocket sortante vers le Hub et apparaît **En ligne** sur le tableau de bord en quelques secondes.

## Utilisation sécurisée avec `docker-socket-proxy` (recommandé)

Monter `/var/run/docker.sock` directement dans un conteneur donne un accès complet à l’API Docker (même avec `:ro`, un client peut quand même envoyer des requêtes `POST`).  
Pour appliquer strictement le **principe du moindre privilège**, vous pouvez intercaler un proxy lecture seule (`tecnativa/docker-socket-proxy`) qui n’autorise **que la lecture des conteneurs** (`CONTAINERS=1`, `POST=0`) :

```yaml
name: moenito-agent

services:
  docker-socket-proxy:
    image: tecnativa/docker-socket-proxy:0.3
    container_name: moenito-socket-proxy
    restart: unless-stopped
    read_only: true
    tmpfs:
      - /run
    environment:
      CONTAINERS: "1"   # autorise uniquement la liste et les stats des conteneurs
      POST: "0"         # interdit toute écriture / démarrage / arrêt / suppression
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    networks:
      - moenito-agent-net

  agent:
    image: ghcr.io/zarevskaya/moenito-agent:0.1.0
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
      - /proc:/host/proc:ro
      - /sys:/host/sys:ro
      # Aucun montage /var/run/docker.sock nécessaire ici !
    networks:
      - moenito-agent-net

networks:
  moenito-agent-net:
    driver: bridge
```

> **Note** : Si Docker n’est pas installé sur la machine surveillée, il suffit de définir `MOENITO_DISABLE_DOCKER=true` et de ne monter ni le socket ni le proxy.

## Développement & Tests

```bash
make test-go      # Lance tous les tests unitaires Go (shared, agent, hub)
make build        # Compile le frontend PWA, l'embarque dans le Hub, et compile Hub + Agent
```
