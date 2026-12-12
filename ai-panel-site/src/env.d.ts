/// <reference types="astro/client" />

// Starlight virtual modules used by our component overrides (no published typings).
declare module 'virtual:starlight/user-config' {
  const config: any;
  export default config;
}
declare module 'virtual:starlight/components/EditLink' {
  const C: any;
  export default C;
}
declare module 'virtual:starlight/components/LastUpdated' {
  const C: any;
  export default C;
}
declare module 'virtual:starlight/components/Pagination' {
  const C: any;
  export default C;
}
