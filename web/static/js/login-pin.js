
(() => {
  const modal = document.getElementById('pinLoginModal');
  if (!modal) return;
  const boxes = modal.querySelectorAll('.pin-otp input');
  const pinValue = document.getElementById('pinValue');
  boxes.forEach((box, index) => {
    box.addEventListener('input', () => {
      box.value = box.value.replace(/\D/g, '').slice(0, 1);
      if (box.value && index < boxes.length - 1) boxes[index + 1].focus();
    });
    box.addEventListener('keydown', (event) => {
      if (event.key === 'Backspace' && !box.value && index > 0) boxes[index - 1].focus();
    });
  });
  modal.querySelector('form').addEventListener('submit', () => {
    let pin = '';
    boxes.forEach((box) => { pin += box.value.trim(); });
    pinValue.value = pin;
  });
  if (!modal.hidden) boxes[0]?.focus();
})();
