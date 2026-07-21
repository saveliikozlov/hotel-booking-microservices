path "sys/health" {
  capabilities = ["read"]
}

path "sys/seal-status" {
  capabilities = ["read"]
}

path "sys/mounts" {
  capabilities = ["read", "sudo"]
}

path "sys/auth" {
  capabilities = ["read", "sudo"]
}

path "sys/audit" {
  capabilities = ["read", "sudo"]
}

path "sys/policies/acl" {
  capabilities = ["list"]
}

path "sys/policies/acl/course-*" {
  capabilities = ["create", "read", "update", "delete"]
}

path "kv/data/course-demo/*" {
  capabilities = ["create", "read", "update", "delete"]
}

path "kv/metadata/course-demo/*" {
  capabilities = ["create", "read", "update", "delete", "list"]
}

path "auth/approle/role/team-04-demo" {
  capabilities = ["create", "read", "update", "delete"]
}

path "auth/approle/role/team-04-demo/*" {
  capabilities = ["create", "read", "update", "delete", "list"]
}

path "auth/token/lookup-self" {
  capabilities = ["read"]
}

path "auth/token/revoke-self" {
  capabilities = ["update"]
}

path "sys/capabilities-self" {
  capabilities = ["update"]
}
