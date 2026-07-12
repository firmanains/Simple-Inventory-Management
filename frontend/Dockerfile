FROM node:22-alpine

WORKDIR /app

# package-lock.json is intentionally not copied: npm has a long-standing bug
# (npm/cli#4828) where a lockfile generated on one platform (this project is
# developed on macOS/arm64) omits optional-dependency entries for other
# platforms, so installing it verbatim inside this linux/musl image fails to
# resolve native bindings (e.g. rolldown). Resolving fresh from package.json
# avoids that at the cost of exact lockfile reproducibility.
COPY package.json ./
RUN npm install

COPY . .

EXPOSE 3000

CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]
