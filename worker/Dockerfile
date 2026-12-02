# The Mandate worker. Built from the repository root (compose.yaml), so the
# platform package harness_platform (platform/py) sits beside the worker
# package in /app, where `python -m mandate_worker` finds both:
#   docker build -f worker/Dockerfile .
FROM python:3.12-slim

# bubblewrap and socat are what the Agent SDK's command sandbox uses on Linux;
# ca-certificates for the AI provider's TLS. No git and no curl: the worker
# clones nothing and fetches nothing but the AI provider and the core.
RUN apt-get update \
 && apt-get install -y --no-install-recommends bubblewrap socat ca-certificates \
 && rm -rf /var/lib/apt/lists/*

RUN groupadd -g 10001 worker && useradd -u 10001 -g 10001 -m -d /home/worker worker

WORKDIR /app
# requirements.txt is the hashed lock compiled from requirements.in:
#   uv pip compile requirements.in --generate-hashes --universal --python-version 3.12 -o requirements.txt
COPY worker/requirements.txt .
RUN pip install --no-cache-dir --require-hashes -r requirements.txt

COPY platform/py/harness_platform ./harness_platform
COPY worker/mandate_worker ./mandate_worker
COPY worker/agents ./agents
COPY worker/prompts ./prompts
COPY worker/config ./config

USER 10001:10001
# MANDATE_WORK_DIR is a tmpfs in compose (read-only root): run directories,
# transcripts and the local audit file live there and go with the container.
ENV HOME=/home/worker PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1 \
    MANDATE_WORKER_ROOT=/app HARNESS_APP_ROOT=/app MANDATE_WORK_DIR=/tmp/mandate \
    CORE_URL=http://core:8803
ENTRYPOINT ["python", "-m", "mandate_worker"]
