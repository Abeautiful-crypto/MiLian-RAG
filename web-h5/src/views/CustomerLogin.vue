<template>
  <div class="h5-page login">
    <div class="login__brand">
      <div class="login__logo">米</div>
      <h1>米连智能客服</h1>
      <p>登录后提问，机器人答不上来会直接转人工客服</p>
    </div>

    <div class="tabs">
      <button :class="{ on: mode === 'login' }" @click="switchMode('login')">登录</button>
      <button :class="{ on: mode === 'register' }" @click="switchMode('register')">注册</button>
    </div>

    <form class="login__form" @submit.prevent="onSubmit">
      <label>
        <span>账号</span>
        <input v-model="form.username" autocomplete="username" placeholder="3-32 位，字母数字均可" />
      </label>
      <label v-if="mode === 'register'">
        <span>昵称（可选）</span>
        <input v-model="form.nickname" maxlength="20" placeholder="坐席会看到这个名字" />
      </label>
      <label>
        <span>密码</span>
        <input
          v-model="form.password"
          type="password"
          :autocomplete="mode === 'login' ? 'current-password' : 'new-password'"
          placeholder="至少 6 位"
        />
      </label>
      <p v-if="error" class="login__error">{{ error }}</p>
      <button type="submit" class="login__submit" :disabled="loading">
        {{ loading ? '处理中…' : mode === 'login' ? '登录' : '注册并登录' }}
      </button>
    </form>

    <p class="login__hint">登录仅用于会话归属与转人工识别；提问范围仍是公开知识库。</p>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { useStaffAuthStore } from '@/stores/staffAuth'

const store = useStaffAuthStore()
const router = useRouter()
const route = useRoute()

const mode = ref<'login' | 'register'>('login')
const form = reactive({ username: '', password: '', nickname: '' })
const error = ref('')
const loading = ref(false)

function switchMode(next: 'login' | 'register') {
  mode.value = next
  error.value = ''
}

async function onSubmit() {
  error.value = ''
  if (!form.username.trim() || !form.password) {
    error.value = '请输入账号与密码'
    return
  }
  loading.value = true
  try {
    if (mode.value === 'register') {
      await store.register(form.username.trim(), form.password, form.nickname.trim())
    } else {
      await store.login(form.username.trim(), form.password)
    }
    const redirect = (route.query.redirect as string) || '/'
    await router.replace(redirect)
  } catch (err) {
    error.value = err instanceof Error ? err.message : '操作失败'
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login {
  padding: 40px 24px;
  justify-content: flex-start;
}
.login__brand {
  text-align: center;
  margin-bottom: 24px;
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
  line-height: 1.6;
}
.tabs {
  display: flex;
  background: #eef2f8;
  border-radius: 10px;
  padding: 4px;
  margin-bottom: 18px;
}
.tabs button {
  flex: 1;
  padding: 9px;
  border: none;
  background: transparent;
  border-radius: 8px;
  font-size: 14px;
  color: #5c6672;
}
.tabs button.on {
  background: #fff;
  color: #3b6cf5;
  font-weight: 600;
  box-shadow: 0 1px 4px rgba(38, 48, 65, 0.08);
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
  margin-top: 20px;
  text-align: center;
  font-size: 12px;
  color: #9aa6b6;
  line-height: 1.6;
}
</style>
