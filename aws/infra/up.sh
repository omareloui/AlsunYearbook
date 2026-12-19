#!/usr/bin/env bash
# Creates (or completes) the Alsun Yearbook's part of the pantheon host: ECR repository, log
# group, secrets, task definition and service. The host itself (instance, data
# volume, Caddy, snapshots) is in the pantheon repo: run its host/up.sh first.
# Safe to re-run.
#
#   [JWT_SECRET=…] aws/infra/up.sh [image]
#
# JWT_SECRET is only read when /alsun/JWT_SECRET doesn't exist yet
# (`set -a; . ./.env; set +a` loads it). With an image the task definition
# is registered with it; without one the existing task definition is kept (the
# first run needs an image, CI then pushes the next ones). DESIRED=0 creates
# the service stopped.
set -euo pipefail

cd "$(dirname "$0")"

IMAGE="${1:-}"
REGION="${AWS_REGION:-eu-central-1}"
DESIRED="${DESIRED:-1}"
CLUSTER=pantheon
SERVICE=alsun-service
FAMILY=alsun-task

export AWS_REGION="$REGION" AWS_PAGER=""
ACCOUNT=$(aws sts get-caller-identity --query Account --output text)

log() { printf '\033[1m==> %s\033[0m\n' "$*"; }

aws ecs describe-clusters --clusters "$CLUSTER" --query 'clusters[?status==`ACTIVE`].clusterName' --output text | grep -q . || {
  echo "no ECS cluster $CLUSTER: run host/up.sh of the pantheon repo first" >&2
  exit 1
}

if ! aws ecr describe-repositories --repository-names alsun >/dev/null 2>&1; then
  log "Creating the ECR repository"
  aws ecr create-repository --repository-name alsun --image-scanning-configuration scanOnPush=true >/dev/null
fi
aws ecr put-lifecycle-policy --repository-name alsun --lifecycle-policy-text file://ecr-lifecycle.json >/dev/null
aws logs create-log-group --log-group-name /ecs/alsun 2>/dev/null || true
aws logs put-retention-policy --log-group-name /ecs/alsun --retention-in-days 14

# --- Secrets (SSM), kept once there --------------------------------------
for name in JWT_SECRET; do
  aws ssm get-parameter --name "/alsun/$name" >/dev/null 2>&1 && continue
  value="${!name:-}"
  if [ -z "$value" ]; then
    echo "no /alsun/$name: set $name (from .env: set -a; . ../../.env; set +a) and re-run," >&2
    echo "or put it with: aws ssm put-parameter --type SecureString --name /alsun/$name --value ..." >&2
    exit 1
  fi
  log "Storing /alsun/$name"
  aws ssm put-parameter --name "/alsun/$name" --type SecureString --value "$value" >/dev/null
  unset value
done

# --- IAM: the task execution role reads the secrets -------------------------
aws iam put-role-policy --role-name ecsTaskExecutionRole --policy-name alsun-ssm-secrets \
  --policy-document "{
    \"Version\": \"2012-10-17\",
    \"Statement\": [{
      \"Effect\": \"Allow\",
      \"Action\": \"ssm:GetParameters\",
      \"Resource\": \"arn:aws:ssm:$REGION:$ACCOUNT:parameter/alsun/*\"
    }]
  }"

# --- Task definition and service --------------------------------------------
if [ -z "$IMAGE" ] && ! aws ecs describe-task-definition --task-definition "$FAMILY" >/dev/null 2>&1; then
  echo "no $FAMILY yet, pass an image: aws/infra/up.sh $ACCOUNT.dkr.ecr.$REGION.amazonaws.com/alsun:<tag>" >&2
  exit 1
fi
if [ -n "$IMAGE" ]; then
  log "Registering $FAMILY with $IMAGE"
  TASK_DEF_FILE=$(mktemp)
  sed -e "s|__IMAGE__|$IMAGE|" -e "s|__ACCOUNT__|$ACCOUNT|g" -e "s|__REGION__|$REGION|g" \
    task-definition.json >"$TASK_DEF_FILE"
  aws ecs register-task-definition --cli-input-json "file://$TASK_DEF_FILE" >/dev/null
  rm -f "$TASK_DEF_FILE"
fi
TASK_DEF=$(aws ecs describe-task-definition --task-definition "$FAMILY" --query taskDefinition.taskDefinitionArn --output text)

SERVICE_STATUS=$(aws ecs describe-services --cluster "$CLUSTER" --services "$SERVICE" --query 'services[0].status' --output text 2>/dev/null || true)
if [ "$SERVICE_STATUS" != "ACTIVE" ]; then
  log "Creating $SERVICE (desired $DESIRED)"
  aws ecs create-service --cluster "$CLUSTER" --service-name "$SERVICE" --task-definition "$TASK_DEF" \
    --desired-count "$DESIRED" --launch-type EC2 \
    --deployment-configuration 'minimumHealthyPercent=0,maximumPercent=100,deploymentCircuitBreaker={enable=true,rollback=true}' \
    >/dev/null
elif [ -n "$IMAGE" ]; then
  aws ecs update-service --cluster "$CLUSTER" --service "$SERVICE" --task-definition "$TASK_DEF" --desired-count "$DESIRED" >/dev/null
fi

log "Done"
echo "service: $SERVICE on $CLUSTER, https://alsun.omareloui.com"
