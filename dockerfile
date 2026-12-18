ARG GO_COMPILE_IMAGE_VER=1.27.3-alpine
ARG ARD_MIGRATOR_BIN=ard-migrate
ARG ARD_SERVER_BIN=ard-server

# ---- Builder ----------------

FROM golang:${GO_COMPILE_IMAGE_VER} AS builder

ENV CGO_ENABLED=0 GOOS=linux GOARCH=amd64

WORKDIR /ard
COPY ./go.mod ./go.sum ./
RUN go mod download

COPY ./cmd ./cmd
COPY ./internal ./internal


# ---- Run build ----------------

FROM builder AS server
ARG ARD_SERVER_BIN
RUN go build -ldflags="-s -w" -o /build/${ARD_SERVER_BIN} ./cmd/serve/

FROM builder AS migrator
ARG ARD_MIGRATOR_BIN
RUN go build -ldflags="-s -w" -o /build/${ARD_MIGRATOR_BIN} ./cmd/migrate/

# ---- Final image ----------------

FROM ubuntu:26.04
ARG ARD_SERVER_BIN
ARG ARD_MIGRATOR_BIN

ENV SKILL_DIR=/opt/ard/skills
ENV DOCS_DIR=/opt/ard/docs
ENV USER=agent
ENV ARD_DATAPATH=/agent

WORKDIR /

RUN apt-get -o Acquire::Retries=3 update && \
    apt-get -o Acquire::Retries=3 install -y --no-install-recommends \
    ca-certificates \
    python3 \
    python3-venv \
    git \
    curl \
    jq \
    gh \
    shellcheck \
    && rm -rf /var/lib/apt/lists/*

RUN useradd -m -d /home/$USER -s /bin/bash $USER

RUN mkdir $ARD_DATAPATH && chown $USER:$USER $ARD_DATAPATH && chmod 755 $ARD_DATAPATH

COPY --chmod=555 ./README.md ./LICENSE /opt/ard/
COPY --chmod=555 ./docs ${DOCS_DIR}
COPY --chmod=555 ./skills ${SKILL_DIR}
COPY --chmod=555  scripts/entrypoint.sh /opt/ard/entrypoint.sh
COPY --chmod=555 --from=server /build/${ARD_SERVER_BIN} /opt/ard/${ARD_SERVER_BIN}
COPY --chmod=555 --from=migrator /build/${ARD_MIGRATOR_BIN} /opt/ard/${ARD_MIGRATOR_BIN}

# for entrypoint script
ENV ARD_MIGRATOR_BIN=/opt/ard/${ARD_MIGRATOR_BIN}
ENV ARD_SERVER_BIN=/opt/ard/${ARD_SERVER_BIN}

USER $USER

ENTRYPOINT ["/opt/ard/entrypoint.sh"]
