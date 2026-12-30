<script lang="ts">
import Receipt from '../components/Receipt.svelte';
import { balance } from '../services/fees';
</script>
<Receipt {balance} />
