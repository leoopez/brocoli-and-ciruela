interface ImportMetaEnv {
  /** API origin, e.g. https://api.example.org. Unset means same origin. */
  readonly VITE_API_URL?: string
  /** Development only: a session for the development user, from scripts/dev-session.mjs. */
  readonly VITE_DEV_SESSION?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
