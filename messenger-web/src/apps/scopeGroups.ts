// Where each scope an app asks for stands on the page that asks for a
// person's yes: in which group of what it can view (about you, channels and
// conversations, the workspace) or of what it can do (as you, in channels and
// conversations, in the workspace, for the organization); its words are
// scopeBot_<scope> for its bot, scopeYou_<scope> for a person.
export type ScopeGroup = "uc" | "cc" | "wc" | "ua" | "ca" | "wa" | "aa";

/** What it can view, then what it can do, each in the order shown. */
export const VIEWS: ScopeGroup[] = ["uc", "cc", "wc"];
export const ACTIONS: ScopeGroup[] = ["ua", "ca", "wa", "aa"];

export const BOT_GROUPS: Record<string, ScopeGroup> = {
  "app_configurations:read": "ua", "app_configurations:write": "ua", "datastore:read": "ua", "datastore:write": "ua", "managed_apps:install": "ua",
  "remote_files:write": "ua", "remote_files:share": "ua", "app_mentions:read": "ca", "channels:join": "ca", "code_channels:manage": "ca",
  "canvases:write": "ca", "channels:manage": "ca", "channels:write.topic": "ca", "conversations.connect:read": "ca", "files:write": "ca",
  "groups:write.invites": "ca", "groups:write.topic": "ca", "im:write.topic": "ca", "links.embed:write": "ca", "links:write": "ca",
  "mpim:write": "ca", "mpim:write.topic": "ca", "pins:write": "ca", "reactions:write": "ca", "channels:write.invites": "ca", "chat:write": "ca",
  "conversations.connect:write": "ca", "groups:write": "ca", "im:write": "ca", "lists:write": "ca", "chat:write.customize": "ca",
  "chat:write.public": "ca", "calls:write": "wa", "assistant:write": "wa", "commands": "wa", "usergroups:write": "wa", "users:write": "wa",
  "workflow.steps:execute": "wa", "reminders:write": "wa", "conversations.connect:manage": "aa", "calls:read": "wc", "bookmarks:write": "wc",
  "bookmarks:read": "wc", "emoji:read": "wc", "reminders:read": "wc", "remote_files:read": "wc", "team.billing:read": "wc", "team:read": "wc",
  "usergroups:read": "wc", "users:read": "wc", "dnd:read": "wc", "team.preferences:read": "wc", "users.profile:read": "wc", "users:read.email": "wc",
  "canvases:read": "cc", "channels:read": "cc", "groups:read": "cc", "im:read": "cc", "links:read": "cc", "lists:read": "cc",
  "metadata.message:read": "cc", "mpim:history": "cc", "pins:read": "cc", "channels:history": "cc", "files:read": "cc", "groups:history": "cc",
  "im:history": "cc", "mpim:read": "cc", "reactions:read": "cc",
};

/** The administrators' scopes that open something, a person's alone: each has its
 * words, and only its organization's primary owner's yes opens it (Administers.tsx). */
export const ADMIN_SCOPES = [
  "admin", "admin.analytics:read", "admin.app_activities:read", "admin.apps:read", "admin.apps:write", "admin.barriers:read", "admin.barriers:write",
  "admin.conversations:read", "admin.conversations:write", "admin.invites:read", "admin.invites:write", "admin.roles:read", "admin.roles:write",
  "admin.teams:read", "admin.teams:write", "admin.usergroups:read", "admin.usergroups:write", "admin.users:read", "admin.users:write",
  "admin.workflows:read", "admin.workflows:write",
] as const;
export type AdminScope = (typeof ADMIN_SCOPES)[number];

export const YOU_GROUPS: Record<string, ScopeGroup> = {
  ...(Object.fromEntries(ADMIN_SCOPES.map((scope) => [scope, "aa"])) as Record<AdminScope, ScopeGroup>),
  "channels:write": "ua", "dnd:write": "ua", "stars:write": "ua", "users.profile:write": "ua", "chat:write": "ua", "reactions:write": "ua",
  "pins:write": "ua", "users:write": "ua", "im:write": "ua", "mpim:write": "ua", "groups:write": "ua", "channels:write.invites": "ca",
  "channels:write.topic": "ca", "files:write": "ca", "canvases:write": "ca", "lists:write": "ca", "links:write": "ca", "usergroups:write": "wa",
  "reminders:write": "wa", "calls:write": "wa", "search:read": "cc", "search:read.files": "cc", "search:read.im": "cc", "search:read.mpim": "cc",
  "search:read.private": "cc", "search:read.public": "cc", "stars:read": "cc", "channels:history": "cc", "channels:read": "cc",
  "groups:history": "cc", "groups:read": "cc", "im:history": "cc", "im:read": "cc", "mpim:history": "cc", "mpim:read": "cc", "reactions:read": "cc",
  "pins:read": "cc", "links:read": "cc", "search:read.users": "wc", "files:read": "wc", "users:read.email": "wc", "usergroups:read": "wc",
  "emoji:read": "wc", "bookmarks:read": "wc", "bookmarks:write": "wc", "canvases:read": "wc", "lists:read": "wc", "dnd:read": "wc",
  "team:read": "wc", "calls:read": "wc", "remote_files:read": "wc", "users:read": "wc", "reminders:read": "uc", "users.profile:read": "uc",
  "identify": "uc",
};
