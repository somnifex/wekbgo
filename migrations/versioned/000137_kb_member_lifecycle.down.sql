DROP TRIGGER IF EXISTS kb_delete_user ON users;
DROP TRIGGER IF EXISTS kb_delete_tenant_member ON tenant_members;
DROP TRIGGER IF EXISTS kb_revoke_user ON users;
DROP TRIGGER IF EXISTS kb_revoke_tenant_member ON tenant_members;
DROP FUNCTION IF EXISTS kb_revoke_membership();
