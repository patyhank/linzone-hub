obj-m += hid_inzone_battery.o

KDIR ?= /lib/modules/$(shell uname -r)/build
KBUILD_CC_FLAGS := $(shell grep -q '^CONFIG_CC_IS_CLANG=y' $(KDIR)/.config 2>/dev/null && echo 'CC=clang LLVM=1')

all:
	$(MAKE) -C $(KDIR) M=$(CURDIR) $(KBUILD_CC_FLAGS) modules

clean:
	$(MAKE) -C $(KDIR) M=$(CURDIR) clean
