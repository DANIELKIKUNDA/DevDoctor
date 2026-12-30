<script setup lang="ts">
import Receipt from '../components/Receipt.vue';
import { balance } from '../services/fees';
</script>
<template><Receipt :balance="balance" /></template>
