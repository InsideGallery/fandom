export const en = {
  // navigation rail
  nav_all_pages: 'All pages',
  nav_categories: 'Categories',
  nav_recent_changes: 'Recent changes',
  nav_map: 'World map',
  nav_random: 'Random page',
  nav_relations: 'Relations',
  // top bar / search
  search_placeholder: 'Search',
  search_no_results: 'No results.',
  // auth / account panel
  auth_login: 'Log in',
  auth_logout: 'Log out',
  auth_register: 'Register',
  auth_change_password: 'Change password',
  auth_moderation: 'Moderation',
  // reader / article
  reader_loading: 'Loading…',
  reader_not_found: 'Page not found',
  reader_stub: 'This page is a stub.',
  reader_edit: 'Edit',
  reader_history: 'History',
  reader_propose_missing: 'Propose this page',
  // propose / edit
  propose_submit: 'Submit proposal',
  propose_cancel: 'Cancel',
  propose_login_required: 'You must be logged in to propose a page.',
  // moderation
  moderation_title: 'Moderation',
  moderation_no_proposals: 'No pending proposals.',
  // categories
  categories_title: 'Categories',
  // page indexes
  page_index_all: 'All pages',
  page_index_recent: 'Recent changes',
  page_index_empty: 'No published pages yet.',
  page_index_recent_empty: 'No recent changes yet.',
  // errors
  error_load_pages: 'Could not load page list.',
  error_load_page: 'Could not load page.',
  error_load_graph: 'Could not load relations.',
  error_search: 'Search unavailable.',
} as const;

export type DictKey = keyof typeof en;
export type DictShape = Record<DictKey, string>;
