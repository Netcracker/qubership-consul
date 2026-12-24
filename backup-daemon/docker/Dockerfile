# Package mirror overrides for internal builds. `docker build .` without arguments is unchanged.
#   docker build --build-arg APK_REPO=https://mirror.example.com/alpine \
#                --build-arg PIP_INDEX_URL=https://mirror.example.com/api/pypi/group/simple .
FROM ghcr.io/netcracker/qubership-backup-daemon-go:0.1.28

ARG APK_REPO=""
ARG PIP_INDEX_URL=https://pypi.org/simple

ENV CONSUL_HOME=/opt/consul \
    CONSUL_BACKUP=/opt/consul/backup-storage

RUN set -eu; \
    if [ -n "$APK_REPO" ]; then \
      alpine_release="$(cat /etc/alpine-release)"; \
      apk_mirror="${APK_REPO%/}/v${alpine_release%.*}"; \
      printf '%s\n' "$apk_mirror/main" "$apk_mirror/community" > /etc/apk/repositories; \
    fi

COPY backup-daemon.conf /etc/backup-daemon.conf
COPY docker/requirements.txt ${CONSUL_HOME}/requirements.txt
COPY scripts/ ${CONSUL_HOME}/scripts/

RUN set -x \
    && apk add --update --no-cache \
      python3 \
      py3-requests \
      py3-pip \
    && if pip3 install --help | grep -q -- '--break-system-packages'; then PIP_BREAK_FLAG='--break-system-packages'; else PIP_BREAK_FLAG=''; fi \
    && pip3 install --no-cache-dir ${PIP_BREAK_FLAG} --upgrade pip==26.2.1 \
    && pip3 install --no-cache-dir ${PIP_BREAK_FLAG} setuptools \
    && pip3 install --no-cache-dir ${PIP_BREAK_FLAG} -r ${CONSUL_HOME}/requirements.txt \
    && rm -rf /var/cache/apk/*

# Upgrade all tools to avoid vulnerabilities
RUN set -x && apk upgrade --no-cache --available

RUN chmod +x ${CONSUL_HOME}/scripts/*.py

USER 100:0
VOLUME ["${CONSUL_BACKUP}"]
