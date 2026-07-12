export default defineNuxtConfig({
  compatibilityDate: '2026-01-01',
  devtools: { enabled: true },
  runtimeConfig: {
    public: {
      apiBase: 'http://localhost:8080',
      wsUrl: 'ws://localhost:8080/ws',
    },
  },
})
