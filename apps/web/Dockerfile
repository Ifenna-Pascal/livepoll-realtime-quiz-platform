# Build stage: compile the static site.
FROM node:20-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# Leave VITE_API_URL empty to call the API through nginx at /api (same origin).
ARG VITE_API_URL=
ENV VITE_API_URL=$VITE_API_URL
# Public Sepolia pool settings. Vite bakes them into the site at build time.
ARG VITE_SEPOLIA_ESCROW_CONTRACT=
ARG VITE_SEPOLIA_RPC_URL=
ENV VITE_SEPOLIA_ESCROW_CONTRACT=$VITE_SEPOLIA_ESCROW_CONTRACT
ENV VITE_SEPOLIA_RPC_URL=$VITE_SEPOLIA_RPC_URL
RUN npm run build

# Run stage: nginx serves the site and forwards /api to the Go API.
FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
