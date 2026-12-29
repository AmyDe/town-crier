#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: scripts/play-pubsub-setup.sh [--dry-run] <project-id> <dev|prod>

Sets up the Google Cloud side of Google Play real-time notifications for one
environment: the topic Google Play publishes to, and an authenticated push
subscription to the API webhook. Existing resources are updated, so it is safe
to run again.

  <project-id>  Google Cloud project to change
  <dev|prod>    Town Crier environment that receives the notifications
  --dry-run     print the gcloud commands for a first run and call nothing
  --help        show this text

Before a real run, sign in with `gcloud auth login` as a project owner and
enable the Pub/Sub and IAM APIs in the project. The end of the output lists the
values for Pulumi config and Play Console.
USAGE
}

die() {
  printf 'play-pubsub-setup: %s\n\n' "$1" >&2
  usage >&2
  exit 2
}

dry_run=false
project=""
environment=""
for arg in "$@"; do
  case "$arg" in
    --dry-run) dry_run=true ;;
    -h | --help) usage; exit 0 ;;
    -*) die "unknown option: $arg" ;;
    *)
      if [ -z "$project" ]; then
        project="$arg"
      elif [ -z "$environment" ]; then
        environment="$arg"
      else
        die "unexpected argument: $arg"
      fi
      ;;
  esac
done

[ -n "$project" ] && [ -n "$environment" ] || die "a project id and an environment are required"
case "$environment" in
  dev | prod) ;;
  *) die "environment must be dev or prod, not '$environment'" ;;
esac
[[ "$project" =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]$ ]] || die "'$project' is not a project id"

stack="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/infra/Pulumi.$environment.yaml"
api_host="$(sed -n 's/^ *town-crier:apiDomain: *//p' "$stack")"
[ -n "$api_host" ] || die "town-crier:apiDomain is missing from $stack"

endpoint="https://$api_host/v1/webhooks/googleplay"
topic="play-rtdn-$environment"
topic_path="projects/$project/topics/$topic"
subscription="play-rtdn-push-$environment"
push_account="play-rtdn-push-$environment"
push_email="$push_account@$project.iam.gserviceaccount.com"
play_publisher="google-play-developer-notifications@system.gserviceaccount.com"

if [ "$dry_run" = false ]; then
  command -v gcloud > /dev/null || die "gcloud is not installed"
  export CLOUDSDK_CORE_DISABLE_PROMPTS=1
  trap '[ "$?" -eq 0 ] || echo "Setup did not finish. Fix the error above and run it again; a new service account can take a minute to be usable." >&2' EXIT
fi

run() {
  if [ "$dry_run" = true ]; then
    printf 'gcloud'
    printf ' %q' "$@"
    printf '\n'
  else
    gcloud "$@" > /dev/null
  fi
}

# Any failure counts as missing: the create that follows then reports the cause.
exists() {
  [ "$dry_run" = false ] && gcloud "$@" > /dev/null 2>&1
}

if ! exists pubsub topics describe "$topic" --project="$project"; then
  run pubsub topics create "$topic" --project="$project"
fi
run pubsub topics add-iam-policy-binding "$topic" --project="$project" \
  --member="serviceAccount:$play_publisher" --role=roles/pubsub.publisher

if ! exists iam service-accounts describe "$push_email" --project="$project"; then
  run iam service-accounts create "$push_account" --project="$project" \
    --display-name="Google Play notifications push ($environment)"
fi

# Pub/Sub's own service agent signs the push tokens as the push account.
if [ "$dry_run" = true ]; then
  project_number=PROJECT_NUMBER
else
  project_number="$(gcloud projects describe "$project" --format='value(projectNumber)')"
fi
run iam service-accounts add-iam-policy-binding "$push_email" --project="$project" \
  --member="serviceAccount:service-$project_number@gcp-sa-pubsub.iam.gserviceaccount.com" \
  --role=roles/iam.serviceAccountTokenCreator

# Push and retry settings are always sent together: gcloud resets the ones an
# update leaves out.
settings=(
  --project="$project"
  --push-endpoint="$endpoint"
  --push-auth-service-account="$push_email"
  --push-auth-token-audience="$endpoint"
  --ack-deadline=60
  --expiration-period=never
  --message-retention-duration=7d
  --min-retry-delay=10s
  --max-retry-delay=600s
)
if exists pubsub subscriptions describe "$subscription" --project="$project"; then
  attached="$(gcloud pubsub subscriptions describe "$subscription" --project="$project" --format='value(topic)')"
  if [ "$attached" != "$topic_path" ]; then
    echo "Subscription $subscription reads from $attached, not $topic_path. A topic cannot be changed: delete the subscription, then run this again." >&2
    exit 1
  fi
  run pubsub subscriptions update "$subscription" "${settings[@]}" --clear-dead-letter-policy
else
  run pubsub subscriptions create "$subscription" --topic="$topic" "${settings[@]}"
fi

cat <<DONE

Pulumi config, infra/Pulumi.$environment.yaml:
  town-crier:playRtdnAudience: $endpoint
  town-crier:playRtdnServiceAccount: $push_email

Play Console, Monetisation setup, real-time developer notifications:
  Topic name: $topic_path
  Notification content: subscriptions, voided purchases and all one-time products
DONE
