<script>
  import { toasts } from '../stores.js'
</script>

<div class="toast-container">
  {#each $toasts as toast (toast.id)}
    <div class="toast toast-{toast.type}" role="alert">
      {toast.message}
    </div>
  {/each}
</div>

<style>
  .toast-container {
    position: fixed;
    bottom: 24px;
    right: 24px;
    display: flex;
    flex-direction: column;
    gap: 10px;
    z-index: 9999;
    max-width: 420px;
    pointer-events: none;
  }

  .toast {
    padding: 12px 18px;
    border-radius: 8px;
    font-size: 14px;
    font-weight: 500;
    animation: slideIn 0.25s ease;
    word-break: break-word;
  }

  .toast-info {
    background: #1e3a5f;
    border: 1px solid #2d5a8e;
    color: #8ec5fc;
  }

  .toast-success {
    background: #1a3a2a;
    border: 1px solid #2d6b4a;
    color: #6bcf8e;
  }

  .toast-error {
    background: #3a1a1a;
    border: 1px solid #6b2d2d;
    color: #ef9a9a;
  }

  @keyframes slideIn {
    from { transform: translateY(12px); opacity: 0; }
    to   { transform: translateY(0);    opacity: 1; }
  }
</style>
