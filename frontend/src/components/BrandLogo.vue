<template>
  <span class="brand-logo"><span aria-hidden="true" class="brand-mark" />WeKBGo</span>
</template>

<style scoped>
.brand-logo {
  display: inline-flex;
  align-items: center;
  gap: .3em;
  color: var(--app-brand-ink);
  font: 700 var(--brand-size, 20px)/1.2 var(--app-font-family);
  letter-spacing: -.035em;
  white-space: nowrap;
}
.brand-mark {
  width: 1.8em;
  aspect-ratio: 880 / 592;
  background: url('/brand/logo.svg') center / contain no-repeat;
}
:root[theme-mode="dark"] .brand-mark {
  background-image: url('/brand/logo-dark.svg');
}
</style>
