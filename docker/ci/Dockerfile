# The machine every Linux job of CI runs on, see docs/BUILD.md: Ubuntu
# 24.04, the runners' own system, with every system package they use
# already installed, in two images of this one file. A job that runs in
# one downloads nothing from the Ubuntu mirror, which on some days is
# slow enough to hold a job for minutes.
#
# .github/workflows/ci-image.yml builds it and keeps it in GitHub's
# container registry, tagged by a sum of this file. So a change to it
# makes a new image and an unchanged one is pulled as it is. A file this one comes to
# read must join that sum and the job's sparse checkout too, or a change
# to it reuses the old image. Go is in it, the version go.mod names, so a
# job in it downloads none, which took setup-go about 6 s of every job.
# .github/actions/prepare takes this Go when it is the one go.mod names,
# and sets up the one it names otherwise. Node is not in it: setup-node
# finds it in the runner's tool cache at once.
#
# The images below are pinned to a digest, so the same file always means
# the same image. Moving them is a change to this file, which builds anew,
# and Dependabot moves them once a week, see .github/dependabot.yml.
FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS go

# Node, the one pin of it. Every job that needs Node takes this version,
# see .github/actions/node, and make builds the interface only with its
# major. Dependabot moves it within the major. Lent to the walks' machine
# below for the steps that install Playwright's browser, and nowhere else.
FROM node:26.15.0-bookworm-slim@sha256:4a5807762790d6e489c993634938788d597859e636be4c5219f4f3690119ba2f AS node

# golangci-lint, the one pin of it, which make lint runs. The Makefile
# reads its version from this line, and Dependabot moves it. Only its one
# program is taken, for the checkers' image below. The alpine image has
# the same program as the release on GitHub, and is the smaller one.
FROM golangci/golangci-lint:v2.16.0-alpine@sha256:6f57a3cf4ec1cfcfc6d7f17eaf42b139372d760baa4b4ef11323d72d0be28ad5 AS golangci

FROM ubuntu:24.04@sha256:68ee22004a9109b44973313b02ff7b1de250f1de0f5ecb628d73f579aaff33ac AS base

# Every package comes from Ubuntu's archive of the day the image is
# built. The image is built once for each sum of this file and kept in
# the registry, so what the jobs run stays the same until this file
# changes, and the base images' digests pin the rest. Dependabot moves
# them once a week, so the image is built again then with the security
# fixes of that day.

# What a runner has and an Ubuntu image does not: a compiler, git for the
# checkout, ps, curl and the certificates it checks https against, xz and
# zstd, the last for actions/cache, which keeps what it saves with zstd
# when it finds it. GTK and WebKit, which every Go
# job compiles the app's package against, the fuzzing too, since one of
# its targets is there, with pkg-config to find them. And cmake, which
# builds the llama-server we ship when its cache is missed, and patchelf,
# which make looks for before it builds. man-db
# would index every manual page installed, and nobody reads one here. A
# download that stalls is tried again rather than waited on, and a list
# the archive did not hand over stops the build there: apt only warns of
# it, and then finds none of the packages, which hid the 503 behind them.
ENV LANG=C.UTF-8
RUN rm -f /var/lib/man-db/auto-update && \
	printf '%s\n' 'Acquire::Retries "3";' 'Acquire::http::Timeout "20";' >/etc/apt/apt.conf.d/99ci-retries && \
	apt-get -q update --error-on=any && \
	apt-get -q install -y --no-install-recommends \
		pkg-config libgtk-4-dev libwebkitgtk-6.0-dev libsoup-3.0-dev \
		build-essential ca-certificates curl git procps xz-utils zstd \
		cmake patchelf && \
	rm -rf /etc/apt/apt.conf.d/99ci-retries /var/lib/apt/lists/*

# Go, from the official image above, see the head of this file.
COPY --from=go /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:$PATH ETHERTIMES_CI_GO=/usr/local/go/bin/go

LABEL org.opencontainers.image.source=https://github.com/timmrkz/the-ether-times
LABEL org.opencontainers.image.description="The machine ethertimes's Linux CI jobs run on"

# The checkers' machine is the one above with the checkers CI runs,
# golangci-lint and zizmor for make lint and osv-scanner for
# security.yml, each in a folder named for its version. A job fetched
# them from GitHub every time, and a download that failed failed the
# job, for nothing in the change. make lint and security.yml take them
# from ETHERTIMES_CI_TOOLS and fail when it lacks the version they pin.
# golangci-lint comes out of its maker's image above, pinned by digest, so
# Dependabot raises it. osv-scanner is checked against the sha256 here, and
# internal/workflows fails when security.yml's version and this file part,
# so raising it is a line here too. zizmor is installed from requirements.txt, with
# the hashes of its files, by scripts/build-tools.sh as make does, so
# Dependabot raises it. ci-image.yml sums both files into this image's
# tag, so a zizmor raised builds this image anew, and only this one. An
# image of its own, for the two jobs that run them, so the jobs that run
# none pull none of their 49 MB, nor the Python zizmor needs.
#
# The build job, which runs here too, carries the speech library without
# speech synthesis beside the programs, and fetched its archive from
# GitHub on every run. It is here beside the checkers, 9 MB, under
# the name of the release, and carry-libs in internal/appbuild takes it
# from ETHERTIMES_CI_TOOLS and fetches none. internal/workflows fails when
# its sum here and the one carry.go pins part.
FROM base AS checkers
ENV ETHERTIMES_CI_TOOLS=/opt/ci-tools
RUN printf '%s\n' 'Acquire::Retries "3";' 'Acquire::http::Timeout "20";' >/etc/apt/apt.conf.d/99ci-retries && \
	apt-get -q update --error-on=any && \
	apt-get -q install -y --no-install-recommends python3-venv && \
	rm -rf /etc/apt/apt.conf.d/99ci-retries /var/lib/apt/lists/*
RUN --mount=type=bind,source=requirements.txt,target=/tmp/pins/requirements.txt \
	--mount=type=bind,source=scripts/build-tools.sh,target=/tmp/pins/scripts/build-tools.sh \
	version=$(sed -n 's/^zizmor==\([0-9.]*\).*/\1/p' /tmp/pins/requirements.txt) && \
	test -n "$version" && \
	sh /tmp/pins/scripts/build-tools.sh "/opt/ci-tools/zizmor-$version" zizmor && \
	rm -rf /root/.cache/pip
RUN --mount=type=bind,from=golangci,source=/usr/bin/golangci-lint,target=/tmp/golangci-lint \
	version=$(/tmp/golangci-lint version --short) && \
	test -n "$version" && \
	install -D /tmp/golangci-lint "/opt/ci-tools/golangci-lint-$version/golangci-lint"
RUN tmp=$(mktemp -d) && cd "$tmp" && \
	fetch() { curl -sSfL --retry 3 --retry-all-errors -o "$1" "$2" && echo "$3  $1" | sha256sum -c -; } && \
	fetch osv-scanner https://github.com/google/osv-scanner/releases/download/v2.7.1/osv-scanner_linux_amd64 \
		fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8 && \
	fetch sherpa-onnx-v2.0.4-linux-x64-shared-no-tts-lib.tar.bz2 https://github.com/k2-fsa/sherpa-onnx/releases/download/v2.0.4/sherpa-onnx-v2.0.4-linux-x64-shared-no-tts-lib.tar.bz2 \
		dcf27991f0c4becbc631087df6bb7459ebd9a87cbf7d92d5fbd4c77a7ba61293 && \
	install -D -m 644 sherpa-onnx-v2.0.4-linux-x64-shared-no-tts-lib.tar.bz2 /opt/ci-tools/sherpa-onnx-v2.0.4-linux-x64-shared-no-tts-lib.tar.bz2 && \
	install -D osv-scanner /opt/ci-tools/osv-scanner-2.7.1/osv-scanner && \
	cd / && rm -rf "$tmp"

# The walks' machine is the first one above, without the checkers, with
# Chromium for the Playwright the interface pins, with the libraries and
# fonts it needs, in the place Playwright's own images keep them. Of
# Chromium only its headless shell, which is the one a headless launch
# runs, as the walks' is: the full browser beside it would add some
# 170 MB to every pull and never start. ci-image.yml passes the version
# from frontend/package-lock.json, which joins the image's sum, so a
# new Playwright builds a new image. Node is lent from the image above
# for these steps only. See The walks in docs/TESTING.md.
FROM base AS walks
ARG PLAYWRIGHT
ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
RUN --mount=type=bind,from=node,source=/usr/local,target=/opt/node \
	test -n "$PLAYWRIGHT" && \
	PATH="/opt/node/bin:$PATH" npx --yes "playwright@$PLAYWRIGHT" install --with-deps --only-shell chromium && \
	rm -rf /root/.npm /var/lib/apt/lists/*
# Trial of the queue, taken out again before the merge.
