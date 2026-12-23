FROM ghcr.io/netcracker/qubership-backup-daemon-go:0.1.28@sha256:b6c58ca62d5abbeaca615a4548b2c429a3612f5dae6200f1be2b5f72ac041c54

ARG APK_REPO=""
ARG PIP_INDEX_URL=https://pypi.org/simple

ENV CONSUL_HOME=/opt/consul \
    CONSUL_BACKUP=/opt/consul/backup-storage

RUN apk_root="${APK_REPO:-https://dl-cdn.alpinelinux.org/alpine}" && \
    echo "${apk_root%/}/v3.24/main" > /etc/apk/repositories && \
    echo "${apk_root%/}/v3.24/community" >> /etc/apk/repositories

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
