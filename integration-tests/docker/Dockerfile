# Package mirror overrides for internal builds. `docker build .` without arguments is unchanged.
# APK_REPO must also serve the Alpine edge branch.
#   docker build --build-arg APK_REPO=https://mirror.example.com/alpine \
#                --build-arg PIP_INDEX_URL=https://mirror.example.com/api/pypi/group/simple .
FROM ghcr.io/netcracker/qubership-docker-integration-tests:0.6.5

ARG APK_REPO=""
ARG PIP_INDEX_URL=https://pypi.org/simple

# Switch to root for installation of dependencies and packages
# Required for AWS EKS deployments and S3 integration scripts.
USER root

ENV ROBOT_OUTPUT=/opt/robot/output \
    SERVICE_CHECKER_SCRIPT=${ROBOT_HOME}/consul_pods_checker.py

ENV STATUS_CUSTOM_RESOURCE_GROUP=apps
ENV STATUS_CUSTOM_RESOURCE_VERSION=v1
ENV STATUS_CUSTOM_RESOURCE_PLURAL=deployments
ENV STATUS_CUSTOM_RESOURCE_NAME=consul-integration-tests-runner

RUN set -eu; \
    if [ -n "$APK_REPO" ]; then \
      alpine_release="$(cat /etc/alpine-release)"; \
      apk_mirror="${APK_REPO%/}/v${alpine_release%.*}"; \
      printf '%s\n' "$apk_mirror/main" "$apk_mirror/community" > /etc/apk/repositories; \
    fi

RUN mkdir -p ${ROBOT_OUTPUT}

COPY integration-tests/docker/requirements.txt ${ROBOT_HOME}/requirements.txt
COPY integration-tests/docker/consul_pods_checker.py ${ROBOT_HOME}/consul_pods_checker.py
COPY integration-tests/robot ${ROBOT_HOME}

RUN set -x \
    && pip3 install -r ${ROBOT_HOME}/requirements.txt \
    && rm -rf /var/cache/apk/*

    # https://peps.python.org/pep-0668/
RUN apk add --no-cache wget python3 py3-pip

# Upgrade all tools to avoid vulnerabilities
RUN set -x && apk add --update --no-cache apk-tools && apk upgrade --no-cache --available

RUN set -x \
    && pip3 install --no-cache-dir --upgrade pip==26.2.1 \
    && pip3 install --no-cache-dir \
        "setuptools==83.0.0" \
        "jaraco.context==6.1.0" \
        "jaraco.text==4.2.0" \
        "wheel==0.46.2"

# Fix permissions for non-root user (1000:0)
# Added for AWS EKS security policies and S3 adapter scripts.
# When files are copied while USER is root, they get root ownership.
# This fixes ownership for:
# 1. AWS EKS strict security policies that restrict root execution
# 2. S3 upload scripts (inotifywait, s5cmd) from base image that need write access
# 3. Robot Framework to create output files and logs
RUN chown -R 1000:0 ${ROBOT_HOME} && chmod -R 775 ${ROBOT_HOME}

# Switch back to non-root user for AWS EKS security compliance
# Upgrade tools from edge to avoid vulnerabilities
RUN apk_root="${APK_REPO:-https://dl-cdn.alpinelinux.org/alpine}" \
    && echo "${apk_root%/}/edge/main" > /etc/apk/repositories \
    && echo "${apk_root%/}/edge/community" >> /etc/apk/repositories \
    && apk add --update --upgrade --no-cache \
      curl libcurl musl musl-utils musl-dev libcrypto3 libssl3 libuuid vim vim-common xxd

USER 1000:0

EXPOSE 8080
VOLUME ["${ROBOT_OUTPUT}"]
