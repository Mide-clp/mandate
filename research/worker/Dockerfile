FROM python:3.12-slim

# bubblewrap and socat are what the Agent SDK's command sandbox uses on Linux.
# git and ca-certificates are for cloning public repositories during research.
RUN apt-get update \
 && apt-get install -y --no-install-recommends bubblewrap socat git ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*

RUN groupadd -g 10001 worker && useradd -u 10001 -g 10001 -m -d /home/worker worker \
 && mkdir -p /workspace && chown 10001:10001 /workspace
# compose.yaml runs it as 65532 with /workspace a bind mount under DATA_DIR.

WORKDIR /app
# requirements.txt is the hashed lock compiled from requirements.in:
#   uv pip compile requirements.in --generate-hashes --universal --python-version 3.12 -o requirements.txt
COPY research/worker/requirements.txt .
RUN pip install --no-cache-dir --require-hashes -r requirements.txt

# Built from the repository root (compose.yaml, service research-worker) so
# the platform package research_platform (research/platform/py) sits beside
# the worker package in /app, where `python -m worker.main` finds both.
COPY research/platform/py/research_platform ./research_platform
COPY research/worker/worker ./worker
COPY research/worker/prompts ./prompts
COPY research/worker/config ./config
COPY research/worker/tests ./tests
COPY research/worker/agents ./agents
COPY research/worker/evals ./evals

USER worker
ENV HOME=/home/worker PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
ENTRYPOINT ["python", "-m", "worker.main"]
