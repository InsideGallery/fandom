import type { AccountResponse } from '@/features/auth/api';

const moderationBasePath = '/api/v1/wiki/moderation';
const moderationQueuePath = '/api/v1/wiki/moderation/proposals';
const moderatorRoles = new Set(['moderator', 'superadmin']);

export function hasModeratorScope(account?: AccountResponse | null): boolean {
  if (!account) {
    return false;
  }

  const roleID = account.role_id.trim().toLocaleLowerCase('en-US');
  if (moderatorRoles.has(roleID)) {
    return true;
  }

  return (account.extra_scopes ?? []).some(scopeGrantsModeration);
}

function scopeGrantsModeration(rawScope: string): boolean {
  const scope = rawScope.trim();

  if (scope === '*') {
    return true;
  }

  const [method, ownership, path] = scope.split(':', 3);
  if (!method || !ownership || !path) {
    return false;
  }

  if (method !== 'write' && method !== '*') {
    return false;
  }

  if (ownership !== 'admin' && ownership !== '*') {
    return false;
  }

  return pathMatches(path, moderationBasePath) || pathMatches(path, moderationQueuePath);
}

function pathMatches(scopePath: string, requestPath: string): boolean {
  if (scopePath === '*' || scopePath === requestPath) {
    return true;
  }

  const wildcardIndex = scopePath.indexOf('*');
  if (wildcardIndex < 0) {
    return false;
  }

  return requestPath.startsWith(scopePath.slice(0, wildcardIndex));
}
