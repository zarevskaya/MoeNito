# MoeNito

Système de monitoring serveur auto-hébergé léger, mono-utilisateur, composé d’un **Hub** Go + React/PWA (embarqué via `go:embed`) et d’un **Agent** Go statique minimaliste.

## Architecture

- **`shared/`** : contrats métier (`model`) et protocole JSON versionné `v1` (`protocol`) extensibles (`capabilities`, `extensions`).
- **`agent/`** : binaire statique Go (`gopsutil` + client Docker lecture seule compatible `docker-socket-proxy`), connexion WebSocket sortante (`WSS`) vers le Hub.
- **`hub/`** : API REST (`chi`), SQLite pur Go en mode **WAL** (`modernc.org/sqlite`), migrations embarquées, authentification mono-utilisateur (`argon2id` + sessions `HttpOnly`), SSE temps réel, downsampling automatique (`24h` brut → `7j` 5m → `30j` 1h), moteur d’alertes et **Event Bus** découplé (`Notifier` prêt pour Gotify/Webhooks).
- **`web/`** : React + TypeScript + Vite + Tailwind CSS + Recharts + **PWA** (`vite-plugin-pwa`), mobile-first, thème sombre par défaut.

## Démarrage rapide (Docker Compose · GHCR)

1. Copiez le fichier d’environnement :
   ```bash
   cp .env.example .env
   ```
2. Téléchargez et démarrez le **Hub** :
   ```bash
   docker compose pull && docker compose up -d
   ```
3. Ouvrez `http://localhost:8090`, créez votre compte administrateur unique, puis allez dans **Nœuds** pour générer un agent et copier son `docker-compose.yml` pré-rempli.
4. *(Optionnel)* Pour surveiller aussi la machine locale où tourne le Hub, ajoutez `MOENITO_AGENT_TOKEN` dans `.env` puis lancez :
   ```bash
   docker compose --profile agent up -d
   ```

## Utilisation avec `docker-socket-proxy`

Dans le `docker-compose.yml` de l’agent, retirez le montage `/var/run/docker.sock:ro` et définissez :
```yaml
environment:
  MOENITO_DOCKER_HOST: tcp://docker-socket-proxy:2375
```

## Développement & Tests

```bash
make test-go      # Lance tous les tests unitaires Go (shared, agent, hub)
make build        # Compile le frontend PWA, l'embarque dans le Hub, et compile Hub + Agent
```
