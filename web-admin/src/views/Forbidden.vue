<template>
  <div class="state">
    <p class="code">403</p>
    <p class="text">该页面不在您的访问范围内</p>
    <el-button type="primary" @click="$router.replace('/')">返回概览</el-button>
  </div>
</template>

<style scoped>
.state {
  display: grid;
  place-items: center;
  gap: 12px;
  padding: 80px 0;
}
.code {
  margin: 0;
  font-size: 48px;
  font-weight: 700;
  color: #d7dfee;
}
.text {
  margin: 0;
  color: #5c6672;
}
</style>
