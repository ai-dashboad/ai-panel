<template>
  <div class="login-container">
    <div class="login-card">
      <div class="login-header">
        <h1>AI Panel</h1>
        <p>Sign in to your account</p>
      </div>

      <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
        <el-form-item label="Username or Email" prop="usernameOrEmail">
          <el-input
            v-model="form.usernameOrEmail"
            placeholder="Enter your username or email"
            size="large"
            prefix-icon="User"
          />
        </el-form-item>

        <el-form-item label="Password" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            placeholder="Enter your password"
            size="large"
            prefix-icon="Lock"
            show-password
            @keyup.enter="handleLogin"
          />
        </el-form-item>

        <el-form-item>
          <el-button
            type="primary"
            size="large"
            :loading="loading"
            class="login-btn"
            @click="handleLogin"
          >
            Sign In
          </el-button>
        </el-form-item>
      </el-form>

      <div class="login-footer">
        <span>Don't have an account?</span>
        <router-link to="/register">Create one</router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useUserStore } from '@/stores/modules/user'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'

const router = useRouter()
const route = useRoute()
const userStore = useUserStore()

const formRef = ref<FormInstance>()
const loading = ref(false)

const form = reactive({
  usernameOrEmail: '',
  password: '',
})

const rules: FormRules = {
  usernameOrEmail: [
    { required: true, message: 'Please enter your username or email', trigger: 'blur' },
  ],
  password: [
    { required: true, message: 'Please enter your password', trigger: 'blur' },
    { min: 6, message: 'Password must be at least 6 characters', trigger: 'blur' },
  ],
}

async function handleLogin() {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return

  loading.value = true
  try {
    await userStore.login(form)
    ElMessage.success('Login successful')
    const redirect = route.query.redirect as string
    router.push(redirect || '/dashboard')
  } catch (error: any) {
    ElMessage.error(error.message || 'Login failed')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped lang="scss">
.login-container {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background:
    radial-gradient(900px 500px at 10% 0%, rgba(249, 115, 22, 0.28), transparent 55%),
    radial-gradient(700px 400px at 90% 100%, rgba(234, 88, 12, 0.18), transparent 50%),
    linear-gradient(160deg, #1a1512 0%, #2a1d16 45%, #3b2418 100%);
  padding: 20px;
}

.login-card {
  width: 100%;
  max-width: 420px;
  background: #fffdfb;
  border-radius: 18px;
  padding: 40px;
  border: 1px solid rgba(255, 255, 255, 0.35);
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.35);
}

.login-header {
  text-align: center;
  margin-bottom: 32px;

  h1 {
    font-family: var(--ap-font-display);
    font-size: 30px;
    font-weight: 800;
    color: #1c1410;
    margin-bottom: 8px;
  }

  p {
    color: #7a6a5c;
    font-size: 14px;
  }
}

.login-btn {
  width: 100%;
}

.login-footer {
  text-align: center;
  margin-top: 24px;
  font-size: 14px;
  color: #7a6a5c;

  a {
    color: #ea580c;
    text-decoration: none;
    margin-left: 4px;
    font-weight: 600;

    &:hover {
      text-decoration: underline;
    }
  }
}
</style>
