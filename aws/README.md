# AWS deployment

The yearbook runs on the shared **pantheon** host (one `t4g.small` ECS host in `eu-central-1`, see the `pantheon` repo), next to Tyche, Takt and Links:

- **Task** `alsun-task` (`networkMode: host`): `alsun-container` on `127.0.0.1:3100`. Caddy (pantheon's `edge-task`) serves `https://alsun.omareloui.com` and proxies to it.
- **Data**: `/srv/pantheon/alsun/data` on the pantheon data volume → `/app/data`: `alsun.db` (SQLite) and `images/` (the users' pictures). Pantheon's daily snapshot policy covers both.
- **Env**: `APP_ENV=production`, `ADDR`, `DB_PATH`, `IMAGES_DIR`, `TOKEN_EXPIRES_IN=30d`, `GA_ID`, `GOMEMLIMIT=60MiB` (image uploads are decoded in memory). **Secret** (SSM SecureString, read by `ecsTaskExecutionRole` through its `alsun-ssm-secrets` policy): `/alsun/JWT_SECRET`.
- **Deploys**: pushing to `main` runs `.github/workflows/deploy.yml` (tests → arm64 runner → ECR `alsun` → new `alsun-task` revision) and waits until `/health` serves the new commit. The service runs a single task (`minimumHealthyPercent=0`): a few seconds of downtime.
- **Image**: `Dockerfile`, a static `CGO_ENABLED=0` binary in distroless, as uid 1001 (the owner of the data dir). `GIT_SHA` build arg → `/health`'s `commit`.

## Setup

1. Pantheon: the `alsun.omareloui.com` block in its Caddyfile, the `alsun` entry in `MONITOR_APPS`, and the data dir (`sudo mkdir -p /srv/pantheon/alsun/data && sudo chown 1001:1001 /srv/pantheon/alsun/data` over SSM on the current host; `host/user-data.sh` does it for new ones).
2. DNS: an A record `alsun.omareloui.com` → pantheon's Elastic IP.
3. The first image and the service:

```bash
# first image, by hand (CI pushes the next ones)
aws ecr get-login-password | docker login --username AWS --password-stdin <account>.dkr.ecr.eu-central-1.amazonaws.com
docker buildx build --platform linux/arm64 --build-arg GIT_SHA=$(git rev-parse HEAD) \
  -t <account>.dkr.ecr.eu-central-1.amazonaws.com/alsun:$(git rev-parse HEAD) --push .

JWT_SECRET=$(openssl rand -hex 32) DESIRED=0 aws/infra/up.sh <account>.dkr.ecr.eu-central-1.amazonaws.com/alsun:<sha>
```

(The ECR repository is created by `up.sh`: on a fresh account run it once without an image first; it stops after creating the repository, the log group, the secret and the policy.)

4. Upload the data (below), then `aws ecs update-service --cluster pantheon --service alsun-service --desired-count 1`.

GitHub `Production` environment: secrets `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`; vars `AWS_REGION=eu-central-1`, `ECR_REPOSITORY=alsun`, `ECS_TASK_DEFINITION=alsun-task`, `CONTAINER_NAME=alsun-container`, `ECS_SERVICE=alsun-service`, `ECS_CLUSTER=pantheon`.

## Upload the data

The data comes from the old MongoDB database (`make import`, see the README), into `./data`. Pack a consistent copy of the database with the images:

```bash
rm -rf /tmp/alsun-up && mkdir -p /tmp/alsun-up
sqlite3 data/alsun.db "VACUUM INTO '/tmp/alsun-up/alsun.db'"
cp -r data/images /tmp/alsun-up/images
tar -C /tmp/alsun-up -czf /tmp/alsun-data.tgz alsun.db images

aws s3 mb s3://alsun-upload-<random>
aws s3 cp /tmp/alsun-data.tgz s3://alsun-upload-<random>/alsun-data.tgz
aws s3 presign s3://alsun-upload-<random>/alsun-data.tgz --expires-in 900
```

With the service at 0, on the host (`aws ssm start-session --target <instance id>`):

```bash
cd /srv/pantheon/alsun/data
sudo curl -fsSo /tmp/alsun-data.tgz '<presigned url>'
sudo rm -rf alsun.db alsun.db-wal alsun.db-shm images
sudo tar -xzf /tmp/alsun-data.tgz && sudo rm /tmp/alsun-data.tgz
sudo chown -R 1001:1001 /srv/pantheon/alsun/data
```

Then scale the service to 1 and delete the bucket (`aws s3 rb --force s3://alsun-upload-<random>`).

## Restore

Restoring the whole data volume from a snapshot is in pantheon's README. For the yearbook alone, copy `alsun.db` and `images/` out of a volume restored from a snapshot and put them back as above (service at 0, remove stale `-wal`/`-shm` files, `chown -R 1001:1001`).

## Rotate the session secret

```bash
aws ssm put-parameter --overwrite --type SecureString --name /alsun/JWT_SECRET --value "$(openssl rand -hex 32)"
aws ecs update-service --cluster pantheon --service alsun-service --force-new-deployment
```

It signs everyone out.
