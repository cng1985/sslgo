import { onMounted, onUnmounted, ref } from 'vue'
import http from './api/http'

export function usePagedList(path, filters, refreshMs = 0) {
  const page = ref(1)
  const size = 20
  const total = ref(0)
  const rows = ref([])
  const loading = ref(false)
  const failed = ref(false)
  let sequence = 0
  let timer

  async function load(target = page.value, silent = false) {
    const request = ++sequence
    clearTimeout(timer)
    loading.value = !silent
    try {
      const body = await http.post(path, { ...filters(), page: target, size })
      if (request !== sequence) return
      if (!body.data.length && target > 1) return load(1)
      page.value = body.page
      rows.value = body.data
      total.value = body.total
      failed.value = false
    } catch {
      if (request === sequence) failed.value = true
    } finally {
      if (request === sequence) {
        loading.value = false
        if (refreshMs && !failed.value) timer = setTimeout(() => load(page.value, true), refreshMs)
      }
    }
  }

  onMounted(() => load())
  onUnmounted(() => {
    sequence++
    clearTimeout(timer)
  })
  return { page, size, total, rows, loading, failed, load }
}
