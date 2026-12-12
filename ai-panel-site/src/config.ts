/**
 * Single source of truth for URLs and deploy facts that appear on the site.
 * Change here, rebuild, done.
 */
export const SITE = 'https://docs.ai.dtok.io';
export const CONSOLE_URL = 'https://ai.dtok.io';
export const DEMO_URL = 'https://demo.ai.dtok.io';
export const GITHUB_URL = 'https://github.com/ai-dashboad/ai-panel';
export const GITHUB_ISSUES_URL = `${GITHUB_URL}/issues`;
export const GITHUB_RELEASES_URL = `${GITHUB_URL}/releases`;
export const LICENSE_URL = `${GITHUB_URL}/blob/main/LICENSE`;
export const DELIVERY_URL = `${GITHUB_URL}/blob/main/docs/DELIVERY.md`;

export const INSTALL_CMD = `curl -fsSL ${SITE}/install.sh | bash`;

/** Published image used in compose snippets. Owner: confirm registry path. */
export const IMAGE = 'ghcr.io/ai-dashboad/ai-panel:latest';

export const SEED_ADMIN = 'admin';
