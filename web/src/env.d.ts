interface ImportMetaEnv {
  /** API origin, e.g. https://api.example.org. Unset means same origin. */
  readonly VITE_API_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
