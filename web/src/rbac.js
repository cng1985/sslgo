export function canManage(profile, role) {
  if (profile?.roles?.some(item => item.code === 'admin')) return true
  return role.code !== 'admin' && (role.permissions || []).every(p => profile?.permissions?.includes(p.resource + ':' + p.action))
}

export function effectivePermissions(roles, ids) {
  const result = new Map()
  for (const role of roles) {
    if (!ids.includes(role.id)) continue
    for (const p of role.permissions || []) result.set(p.id, p)
  }
  return [...result.values()]
}

export async function allRoles(http) {
  const roles = []
  for (let page = 1; ; page++) {
    const body = await http.post('/role/list', { page, size: 100 })
    roles.push(...body.data)
    if (!body.data.length || roles.length >= body.total) return roles
  }
}
