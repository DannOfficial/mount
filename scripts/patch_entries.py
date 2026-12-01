path = "/home/z/my-project/mount-repo/api/app.go"
s = open(path).read()
s = s.replace('\t"mountstore/internal/payment"\n\t"mountstore/internal/payment/kasera"\n', '\t"mountstore/internal/payment"\n')
s = s.replace('''	var gateway payment.Gateway
	if cfg.PaymentMode != "disabled" {
		gateway = kasera.New(cfg.KaseraAPIKey, cfg.KaseraBaseURL, nil)
	}
	commerce := service.NewCommerceService(repo, &cfg, settings, notifications, adapters, gateway)
''', '''	commerce := service.NewCommerceService(repo, &cfg, settings, notifications, adapters)
''')
if '"mountstore/internal/payment"' in s and 'payment.' not in s.replace('"mountstore/internal/payment"',''):
    s = s.replace('\t"mountstore/internal/payment"\n', '')
open(path, "w").write(s)
print("api/app.go patched")

path2 = "/home/z/my-project/mount-repo/cmd/server/main.go"
s2 = open(path2).read()
s2 = s2.replace('\t"mountstore/internal/payment"\n\t"mountstore/internal/payment/kasera"\n', '\t"mountstore/internal/payment"\n')
import re
s2 = re.sub(r'\tvar gateway payment\.Gateway\n\tif cfg\.PaymentMode != "disabled" \{\n\t\tgateway = kasera\.New\(cfg\.KaseraAPIKey, cfg\.KaseraBaseURL, nil\)\n\t\}\n', '', s2)
s2 = s2.replace('commerce := service.NewCommerceService(repo, &cfg, settings, notifications, adapters, gateway)',
                'commerce := service.NewCommerceService(repo, &cfg, settings, notifications, adapters)')
if 'payment.' not in s2.replace('"mountstore/internal/payment"',''):
    s2 = s2.replace('\t"mountstore/internal/payment"\n', '')
open(path2, "w").write(s2)
print("cmd/server/main.go patched")
