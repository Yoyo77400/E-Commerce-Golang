# E-Commerce Golang

Boutique en ligne en Go : une API REST, une interface terminal client et une interface terminal admin, accessibles aussi en SSH.

## Stack

- Go 1.27, routeur `net/http` standard
- PostgreSQL 17 (driver `pgx`)
- TUI : Bubble Tea, Bubbles, Huh, Lip Gloss
- SSH : Wish
- Docker Compose

## Architecture

```
cmd/
  server/       API HTTP (:8080)
  client/       TUI client
  admin/        TUI admin
  sshserver/    TUI client et admin via SSH (:2222)
internal/
  api/          handlers HTTP, authentification par jeton
  store/        requêtes PostgreSQL, schema.sql
  auth/         hachage des mots de passe (PBKDF2)
  money/        conversion euros / centimes et TVA
  apiclient/    client HTTP utilisé par les TUI
  tui/client/   écrans client
  tui/admin/    écrans admin
```

Flux : `TUI -> apiclient -> API -> store -> PostgreSQL`

- Prix en centimes, TVA en points de base (2000 = 20 %).
- Le schéma est appliqué au démarrage du serveur.
- Les emails sont simulés dans les logs du serveur.

## Lancer

```bash
cp .env.exemple .env
docker compose up -d --build
```

Définir `POSTGRES_PASSWORD` et `ADMIN_PASSWORD` dans `.env`. API sur `http://localhost:8080` (`GET /health`).

## Interfaces

```bash
docker compose run --rm client
docker compose run --rm admin
ssh -p 2222 client@localhost
ssh -p 2222 admin@localhost
```

Sans Docker : `go run ./cmd/client -api http://localhost:8080` (idem `./cmd/admin`).

## Comptes

### Admin

Créé au démarrage du serveur à partir de `ADMIN_EMAIL` (défaut `admin@esgi.fr`) et `ADMIN_PASSWORD`.

### Utilisateur

Depuis la TUI client : Inscription, puis Confirmer le compte avec le code reçu, puis Connexion.

```bash
curl -X POST localhost:8080/auth/register -d '{"email":"user@test.fr","password":"motdepasse"}'
docker compose logs server | grep MAIL
curl -X POST localhost:8080/auth/confirm -d '{"code":"<CODE>"}'
curl -X POST localhost:8080/auth/login -d '{"email":"user@test.fr","password":"motdepasse"}'
```

### Utilisateur créé par un admin

Depuis la TUI admin (Utilisateurs), ou :

```bash
curl -X POST localhost:8080/admin/users -H "Authorization: Bearer <TOKEN_ADMIN>" \
  -d '{"email":"user2@test.fr","password":"motdepasse","role":"customer","confirmed":true}'
```

## API

Routes connectées : en-tête `Authorization: Bearer <token>`.

| Accès | Routes |
|---|---|
| Public | `POST /auth/register`, `/auth/confirm`, `/auth/login`, `/auth/password/forgot`, `/auth/password/reset` |
| Public | `GET /products`, `GET /products/{reference}` |
| Connecté | `POST /auth/logout`, `GET /me`, `GET /orders` |
| Connecté | `GET /cart`, `POST /cart/items`, `PATCH /cart/items/{reference}`, `DELETE /cart/items/{reference}`, `POST /cart/pay` |
| Admin | `POST /admin/products`, `PUT /admin/products/{reference}`, `DELETE /admin/products/{reference}` |
| Admin | `GET /admin/orders`, `PATCH /admin/orders/{reference}` |
| Admin | `GET /admin/users`, `GET /admin/users/{id}`, `POST /admin/users`, `PATCH /admin/users/{id}`, `DELETE /admin/users/{id}`, `POST /admin/users/{id}/confirm` |

Filtres de `GET /products` : `q`, `category`, `min_price`, `max_price`, `min_ttc`, `max_ttc` (en centimes).

## Règles métier

- Mot de passe : 8 caractères minimum.
- Durée de validité : session 24 h, code de confirmation 24 h, code de réinitialisation 30 min.
- Panier : un seul ouvert par utilisateur, quantité de 1 à 100 par produit.
- Paiement simulé : carte 16 chiffres, expiration `MM/AA`, CVC 3 chiffres.
- Commande : `paid -> shipping -> delivered`, annulation depuis `paid` ou `shipping` avec motif obligatoire.
- Un produit présent dans un panier ou une commande ne peut pas être supprimé.

## Variables d'environnement

| Variable | Rôle |
|---|---|
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | Base PostgreSQL |
| `DATABASE_URL` | Connexion du serveur à la base |
| `HTTP_ADDR` | Adresse de l'API (défaut `:8080`) |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | Compte admin initial |
| `API_URL` | URL de l'API pour les TUI et le serveur SSH |
| `SSH_ADDR` | Adresse du serveur SSH (défaut `:2222`) |

## Tests

```bash
go test ./...
```
