<template>
  <div class="h5-page login">
    <div class="login__brand">
      <div class="login__logo">米</div>
      <h1>米连员工手册</h1>
      <p>登录后按可见范围查阅制度与工作资料</p>
    </div>

    <form class="login__form" @submit.prevent="onSubmit">
      <label>
        <span>工号 / 账号</span>
        <input v-model="form.username" autocomplete="username" placeholder="账号" />
      </label>
      <label>
        <span>密码</span>
        <input v-model="form.password" type="password" autocomplete="current-password" placeholder="请输入密码" />
      </label>
      <p v-if="error" class="login__error">{{ error }}</p>
      <button type="submit" class="login__submit" :disabled="loading">
        {{ loading ? '登录中…' : '登录' }}
      </button>
    </form>

    <p class="login__hint">使用管理员账号登录（admin / admin123），可查阅全部制度与工作资料</p>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { useStaffAuthStore } from '@/stores/staffAuth'

const store = useStaffAuthStore()
const router = useRouter()
const route = useRoute()
const form = reactive({ username: '', password: '' })
const error = ref('')
const loading = ref(false)

async function onSubmit() {
  error.value = ''
  if (!form.username || !form.password) {
    error.value = '请输入账号与密码'
    return
  }
  loading.value = true
  try {
    await store.login(form.username, form.password)
    const redirect = (route.query.redirect as string) || '/staff'
    await router.replace(redirect)
  } catch (err) {
    error.value = err instanceof Error ? err.message : '登录失败'
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login {
  padding: 48px 24px;
  justify-content: flex-start;
}
.login__brand {
  text-align: center;
  margin-bottom: 32px;
}
.login__logo {
  width: 56px;
  height: 56px;
  margin: 0 auto 14px;
  border-radius: 16px;
  display: grid;
  place-items: center;
  color: #fff;
  font-size: 24px;
  font-weight: 700;
  background: linear-gradient(135deg, #3b6cf5, #7b8ff0);
}
.login__brand h1 {
  margin: 0;
  font-size: 19px;
  color: #263041;
}
.login__brand p {
  margin: 8px 0 0;
  font-size: 13px;
  color: #8a95a5;
}
.login__form {
  display: grid;
  gap: 14px;
}
.login__form label {
  display: grid;
  gap: 6px;
  font-size: 13px;
  color: #5c6672;
}
.login__form input {
  height: 46px;
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 0 12px;
  font-size: 15px;
  outline: none;
}
.login__form input:focus {
  border-color: #3b6cf5;
}
.login__submit {
  height: 46px;
  border: none;
  border-radius: 10px;
  background: linear-gradient(135deg, #3b6cf5, #7b8ff0);
  color: #fff;
  font-size: 16px;
  font-weight: 600;
}
.login__error {
  margin: 0;
  color: #e05252;
  font-size: 13px;
}
.login__hint {
  margin-top: 24px;
  text-align: center;
  font-size: 12px;
  color: #9aa6b6;
}
</style>
