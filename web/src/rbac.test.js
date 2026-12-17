import test from 'node:test'
import assert from 'node:assert/strict'
import { allRoles, canManage, effectivePermissions } from './rbac.js'

const list = { id: 1, resource: 'certificate', action: 'list' }
const read = { id: 2, resource: 'task', action: 'list' }
const roles = [{ id: 1, permissions: [list] }, { id: 2, permissions: [list, read] }]
test('多角色合并权限并去重，清空后无权限', () => {
  assert.deepEqual(effectivePermissions(roles, [1, 2]), [list, read])
  assert.deepEqual(effectivePermissions(roles, []), [])
})
test('委派只能管理已持有的权限，不能分配管理员', () => {
  const profile = { permissions: ['certificate:list'] }
  assert.equal(canManage(profile, roles[0]), true)
  assert.equal(canManage(profile, roles[1]), false)
  assert.equal(canManage(profile, { code: 'admin' }), false)
})
test('可分配角色覆盖所有分页', async () => {
  const rows = await allRoles({ post: async (_, { page }) => ({ data: [roles[page - 1]], total: 2 }) })
  assert.deepEqual(rows, roles)
})
