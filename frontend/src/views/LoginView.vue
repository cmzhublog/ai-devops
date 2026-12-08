<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import { reactive, shallowRef } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  InputPassword,
} from 'ant-design-vue'
import { SafetyCertificateOutlined } from '@ant-design/icons-vue'
import type { LoginInput } from '../api/identity'

const props = defineProps<{
  connectionError: string
  signIn: (input: LoginInput) => Promise<void>
}>()
defineEmits<{ retry: [] }>()
const form = reactive({ username: '', password: '' })
const pending = shallowRef(false)
const error = shallowRef('')
async function submit() {
  if (pending.value) return
  pending.value = true
  error.value = ''
  try {
    await props.signIn({ ...form })
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '登录失败，请重试'
  } finally {
    form.password = ''
    pending.value = false
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-intro">
      <div class="brand-mark">O<span>ps</span></div>
      <h1>让每一次运维<br />都有清晰的归属。</h1>
      <p>连接团队、资源与交付流程，建立可追溯的协作方式。</p>
      <div class="login-map" aria-hidden="true">
        <span>组织与权限</span><i></i><span>资产与资源</span><i></i
        ><span>审批与交付</span>
      </div>
      <p class="login-footnote">运维管理中心</p>
    </section>
    <section class="login-form-panel">
      <div class="login-form-wrap">
        <SafetyCertificateOutlined class="login-shield" />
        <h2>登录工作空间</h2>
        <p class="muted">使用管理员分配的账号继续</p>
        <Alert
          v-if="connectionError"
          type="warning"
          :message="connectionError"
          show-icon
          class="form-alert"
        />
        <Button v-if="connectionError" type="link" @click="$emit('retry')"
          >重新连接</Button
        >
        <Alert
          v-if="error"
          role="alert"
          type="error"
          :message="error"
          show-icon
          class="form-alert"
        />
        <Form layout="vertical" :model="form" @finish="submit">
          <FormItem
            label="登录账号"
            name="username"
            :rules="[{ required: true, message: '请输入登录账号' }]"
            :extra="inputHints.username"
          >
            <Input
              v-model:value="form.username"
              size="large"
              autocomplete="username"
              :maxlength="64"
              placeholder="请输入账号"
            />
          </FormItem>
          <FormItem
            label="登录密码"
            name="password"
            :rules="[{ required: true, message: '请输入密码' }]"
            :extra="'请输入该账号当前密码，最多 72 字节；LDAP 账号使用目录密码。'"
          >
            <InputPassword
              v-model:value="form.password"
              size="large"
              autocomplete="current-password"
              :maxlength="72"
              placeholder="请输入密码"
            />
          </FormItem>
          <Button
            type="primary"
            size="large"
            html-type="submit"
            :loading="pending"
            block
            >登录</Button
          >
        </Form>
        <p class="login-security">账号访问受权限控制，操作将按规则留痕。</p>
      </div>
    </section>
  </main>
</template>
