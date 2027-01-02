# Builds the Android app, see make setup-app. Nothing has to be installed on the
# host, and with --output only the apk ends up there.
FROM node:24-trixie-slim AS node

FROM rust:1.101-slim-trixie AS toolchain
ENV ANDROID_HOME=/opt/android NDK_HOME=/opt/android/ndk/29.0.14206865
RUN apt-get update && apt-get install -y --no-install-recommends openjdk-21-jdk-headless wget unzip pkg-config libdbus-1-dev \
	&& rm -rf /var/lib/apt/lists/*
COPY --from=node /usr/local/bin/node /usr/local/bin/
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx
RUN wget -nv https://dl.google.com/android/repository/commandlinetools-linux-14742923_latest.zip -O /tmp/tools.zip \
	&& mkdir -p $ANDROID_HOME/cmdline-tools && unzip -q /tmp/tools.zip -d $ANDROID_HOME/cmdline-tools \
	&& mv $ANDROID_HOME/cmdline-tools/cmdline-tools $ANDROID_HOME/cmdline-tools/latest && rm /tmp/tools.zip
RUN yes | $ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager --licenses >/dev/null \
	&& $ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager "platform-tools" "platforms;android-34" "platforms;android-37.0" "build-tools;36.0.0" "ndk;29.0.14206865" >/dev/null
RUN $ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager "platforms;android-36" >/dev/null && rustup target add aarch64-linux-android

FROM toolchain AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
# The key that signs the apk is in the cache too. With another key Android wants
# the app to be removed before it installs a new version.
RUN --mount=type=cache,id=signalk-setup-cargo,target=/usr/local/cargo/registry \
	--mount=type=cache,id=signalk-setup-target,target=/app/src-tauri/target \
	--mount=type=cache,id=signalk-setup-gradle,target=/root/.gradle \
	--mount=type=cache,id=signalk-setup-key,target=/root/.android \
	npx tauri android build --ci --apk --target aarch64 \
	&& cp src-tauri/gen/android/app/build/outputs/apk/universal/release/app-universal-release.apk /signalk-setup.apk

FROM scratch
COPY --from=build /signalk-setup.apk /
