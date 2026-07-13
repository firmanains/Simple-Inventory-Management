export default defineNuxtConfig({
  compatibilityDate: '2026-01-01',
  devtools: { enabled: true },
  modules: ['@nuxtjs/tailwindcss'],
  runtimeConfig: {
    // Server-only (never sent to the client bundle): SSR/nitro runs inside
    // the backend's Docker network, where "localhost" would mean the
    // frontend container itself, not the backend. Override via
    // NUXT_API_BASE_SERVER (docker-compose.yml sets it to http://backend:8080).
    apiBaseServer: 'http://localhost:8080',
    public: {
      // Browser-facing: the user's machine reaches the backend via its
      // published port, not the Docker service name.
      apiBase: 'http://localhost:8080',
      wsUrl: 'ws://localhost:8080',
    },
  },
})
