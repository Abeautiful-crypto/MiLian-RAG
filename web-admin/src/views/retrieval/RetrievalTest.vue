<template>
  <div class="page">
    <h2>检索测试</h2>
    <p class="sub">以客户 / 员工身份检索，验证三级权限过滤是否生效（越权证据来源）。</p>
    <el-empty description="检索测试页将在 P4 接入身份切换与 blocked_ids 展示" />
  </div>
</template>

<script setup lang="ts"></script>

<style scoped>
h2 {
  margin: 0;
  font-size: 18px;
  color: #263041;
}
.sub {
  margin: 6px 0 16px;
  color: #8a95a5;
  font-size: 13px;
}
</style>
