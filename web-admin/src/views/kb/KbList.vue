<template>
  <div class="page">
    <header class="page__head">
      <div>
        <h2>{{ title }}</h2>
        <p class="sub">{{ subtitle }}</p>
      </div>
      <el-button type="primary">新增条目</el-button>
    </header>

    <el-empty description="还没有知识条目，先上传一份制度文档试试" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ kbType: string }>()

const titles: Record<string, string> = {
  service: '客服知识库',
  handbook: '员工手册',
  work: '工作资料',
}
const subtitles: Record<string, string> = {
  service: '对外公开内容，检索时仅返回 public 范围',
  handbook: '8 个制度分类，机密条目需指定部门',
  work: '报告 / 项目文档 / 会议纪要',
}

const title = computed(() => titles[props.kbType] ?? '知识库')
const subtitle = computed(() => subtitles[props.kbType] ?? '')
</script>

<style scoped>
.page__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}
h2 {
  margin: 0;
  font-size: 18px;
  color: #263041;
}
.sub {
  margin: 6px 0 0;
  color: #8a95a5;
  font-size: 13px;
}
</style>
