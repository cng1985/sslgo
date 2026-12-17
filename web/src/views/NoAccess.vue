<template>
  <section class="panel">
    <el-empty description="当前账号暂无可访问的页面，请联系租户管理员分配角色。">
      <el-button type="primary" @click="reload">重新检查权限</el-button>
    </el-empty>
  </section>
</template>
<script setup>
function reload() { window.location.reload() }
</script>
