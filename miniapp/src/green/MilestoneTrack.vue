<script setup lang="ts">
import type { MilestoneTrackData } from './milestones'

defineProps<{ track: MilestoneTrackData }>()
</script>

<template>
  <view v-if="track.nodes.length" class="milestone-track">
    <view class="milestone-steps">
      <view v-for="(node, index) in track.nodes" :key="node.name" class="milestone-node"
        :class="{ 'milestone-filled': node.filled, 'milestone-current': index === track.current }"
        :aria-label="node.name + (index === track.current ? '，当前' : node.filled ? '，有记录' : '，未录入')">
        <view class="milestone-marker">
          <view v-if="index > 0" class="milestone-line" :class="{ 'milestone-reached': index <= track.current }" />
          <view class="milestone-dot" />
        </view>
        <text v-if="!track.compact" class="milestone-name">{{ node.name }}</text>
      </view>
    </view>
    <text v-if="track.compact" class="milestone-summary" :class="{ 'milestone-active': track.current >= 0 }">
      {{ track.current >= 0 ? '当前 · ' + track.nodes[track.current].name : '尚未开始' }}
    </text>
  </view>
</template>

<style scoped>
.milestone-track { margin:18rpx 0 20rpx; font-size:24rpx; color:#66766a; text-align:center; }
.milestone-steps { display:flex; }
.milestone-node { flex:1; min-width:0; }
.milestone-marker { display:flex; align-items:center; justify-content:center; height:30rpx; position:relative; }
.milestone-line { position:absolute; left:-50%; width:100%; height:4rpx; background:#dce5df; }
.milestone-line.milestone-reached { background:#29945c; }
.milestone-dot { position:relative; z-index:1; width:65%; max-width:18rpx; border-radius:50%; box-shadow:inset 0 0 0 3rpx #b6c6bc; background:white; }
.milestone-dot::before { content:""; display:block; padding-top:100%; }
.milestone-filled .milestone-dot { background:#29945c; box-shadow:none; }
.milestone-current .milestone-dot { background:#167542; box-shadow:0 0 0 5rpx #ceeeda; }
.milestone-name,.milestone-summary { display:block; margin-top:6rpx; overflow-wrap:anywhere; }
.milestone-current,.milestone-active { font-weight:600; color:#17623f; }
</style>
