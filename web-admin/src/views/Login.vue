<template>
  <div class="login-page">
    <div class="login-card">
      <div class="brand">
        <div class="brand__logo">米</div>
        <div>
          <h1 class="brand__title">米连科技知识库</h1>
          <p class="brand__sub">统一管理端 · 知识入库与检索治理</p>
        </div>
      </div>

      <el-form :model="form" label-position="top" @submit.prevent="onSubmit">
        <el-form-item label="账号">
          <el-input v-model="form.username" placeholder="工号 / 用户名" size="large" autocomplete="username" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input
            v-model="form.password"
            type="password"
            placeholder="登录密码"
            size="large"
            show-password
            autocomplete="current-password"
            @keyup.enter="onSubmit"
          />
        </el-form-item>
        <el-button type="primary" size="large" class="submit" :loading="store.loading" @click="onSubmit">
          登录
        </el-button>
      </el-form>

      <p v-if="error" class="error">{{ error }}</p>
      <p class="hint">系统仅保留管理员角色，账号存于数据库（首次部署用 admin / admin123 登录后可改密码）</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { useAuthStore } from '@/stores/auth'

const store = useAuthStore()
const router = useRouter()
const route = useRoute()
const form = reactive({ username: '', password: '' })
const error = ref('')

async function onSubmit() {
  error.value = ''
  if (!form.username || !form.password) {
    error.value = '请输入账号与密码'
    return
  }
  try {
    await store.login(form.username, form.password)
    const redirect = (route.query.redirect as string) || '/'
    await router.replace(redirect)
  } catch (err) {
    error.value = err instanceof Error ? err.message : '登录失败'
  }
}
</script>

<style scoped>
.login-page {
  min-height: 100vh;
  display: grid;
  place-items: center;
  background: radial-gradient(circle at 20% 20%, #e8efff 0, #f6f8fc 55%, #eef3ff 100%);
}
.login-card {
  width: 400px;
  padding: 40px 36px 28px;
  background: #fff;
  border-radius: 16px;
  box-shadow: 0 16px 40px rgba(38, 48, 65, 0.1);
}
.brand {
  display: flex;
  gap: 14px;
  align-items: center;
  margin-bottom: 28px;
}
.brand__logo {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  display: grid;
  place-items: center;
  color: #fff;
  font-size: 20px;
  font-weight: 700;
  background: linear-gradient(135deg, #3b6cf5, #7b8ff0);
}
.brand__title {
  margin: 0;
  font-size: 19px;
  color: #263041;
}
.brand__sub {
  margin: 4px 0 0;
  font-size: 13px;
  color: #8a95a5;
}
.submit {
  width: 100%;
  margin-top: 8px;
}
.error {
  margin: 12px 0 0;
  color: #e05252;
  font-size: 13px;
}
.hint {
  margin-top: 18px;
  color: #9aa6b6;
  font-size: 12px;
  text-align: center;
}
</style>
