/**
 * The platform's own pages (decision D37): the platform layout's nav and the overview's way to each. Neutral words:
 * these pages speak for every app. Nothing under src/lib/platform imports the research shell or its screen registry
 * (npm run check:platform), and no research route imports from here.
 */
export type PlatformPage = { id: 'overview' | 'notifications' | 'settings' | 'spend'; label: string; short?: string; href: string; line: string };
export const PLATFORM_NAV: PlatformPage[] = [
  { id: 'overview', label: 'Overview', href: '/research/platform', line: 'Every app, its state and what is unread.' },
  { id: 'notifications', label: 'Notifications', href: '/research/platform/notifications', line: 'One Notification Center for every app, grouped by app.' },
  { id: 'settings', label: 'Settings', href: '/research/platform/settings', line: 'One Settings screen: the platform, research and Meme Desk, a segment each.' },
  { id: 'spend', label: 'Spend by app', short: 'Spend', href: '/research/platform/spend', line: 'What each app spent against the platform\'s daily cap.' },
];
