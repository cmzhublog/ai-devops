import { Modal, message } from 'ant-design-vue'

export function confirmDeletion(
  name: string,
  description: string,
  remove: () => Promise<void>,
  after: () => Promise<void>,
) {
  Modal.confirm({
    title: `确认删除“${name}”？`,
    content: description,
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      try {
        await remove()
        message.success('已删除')
        await after()
      } catch (cause) {
        message.error(cause instanceof Error ? cause.message : '删除失败')
        throw cause
      }
    },
  })
}
