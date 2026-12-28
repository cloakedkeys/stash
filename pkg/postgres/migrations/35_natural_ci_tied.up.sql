-- like natural_ci, but names that differ only in capitals are equal, so that
-- the next sort orders them, as on SQLite
CREATE COLLATION IF NOT EXISTS natural_ci_tied (provider = icu, locale = 'en-u-kn-true-ks-level2', deterministic = false);
