declare const payment: unknown;
fetch('/fees/7', {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payment)});
