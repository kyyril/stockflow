INSERT INTO products (sku, name, price, stock, is_active) VALUES
    ('KRT-A4-80', 'Kertas HVS A4 80gsm (Rim)', 54000, 120, TRUE),
    ('TNR-HP-85A', 'Toner Cartridge HP 85A Black', 685000, 8, TRUE),
    ('LAK-OPP-48', 'Lakban Bening OPP 48mm x 90y', 14500, 240, TRUE),
    ('KRD-40X30', 'Kardus Packing Polos 40x30x25cm', 9500, 85, TRUE),
    ('PLK-BBL-50M', 'Bubble Wrap 125cm x 50m', 145000, 6, TRUE),
    ('STP-HD-10', 'Stapler Heavy Duty HD-10', 38000, 32, TRUE),
    ('PRN-THM-58', 'Printer Thermal Resi 58mm USB', 420000, 4, TRUE),
    ('LBL-THM-100', 'Label Thermal 100x150mm (500 pcs)', 48000, 45, TRUE),
    ('MSK-3M-N95', 'Masker Respirator N95 (Box 20)', 195000, 0, TRUE),
    ('SRG-KRT-L', 'Sarung Tangan Karet Gudang Size L', 22000, 60, TRUE),
    ('KBL-UTP-305', 'Kabel LAN UTP Cat6 305m', 1350000, 5, TRUE),
    ('SWT-GIG-8P', 'Switch Gigabit 8-Port Unmanaged', 310000, 14, TRUE),
    ('UPS-APC-650', 'UPS Back-UPS 650VA', 890000, 3, FALSE),
    ('SSD-256-NVME', 'SSD NVMe M.2 256GB', 415000, 18, TRUE);

-- Leave SSD-256-NVME without movements so DELETE can be tested for 204 vs 409.
INSERT INTO stock_movements (product_id, type, qty, note, created_at) VALUES
    (1, 'in', 150, 'Initial warehouse stock', now() - interval '5 days'),
    (1, 'out', 30, 'Sales order #1', now() - interval '2 days'),
    (2, 'in', 12, 'Restock from distributor', now() - interval '4 days'),
    (2, 'out', 4, 'Sales order #1', now() - interval '2 days'),
    (3, 'in', 240, 'Initial warehouse stock', now() - interval '6 days'),
    (4, 'in', 100, 'Initial warehouse stock', now() - interval '6 days'),
    (4, 'out', 15, 'Sales order #2', now() - interval '1 day'),
    (5, 'in', 6, 'Initial warehouse stock', now() - interval '3 days'),
    (6, 'in', 32, 'Initial warehouse stock', now() - interval '7 days'),
    (7, 'in', 4, 'Initial warehouse stock', now() - interval '3 days'),
    (8, 'in', 50, 'Initial warehouse stock', now() - interval '5 days'),
    (8, 'out', 5, 'Sales order #2', now() - interval '1 day'),
    (9, 'in', 10, 'Initial warehouse stock', now() - interval '10 days'),
    (9, 'out', 10, 'Internal safety kit allocation', now() - interval '8 days'),
    (10, 'in', 60, 'Initial warehouse stock', now() - interval '6 days'),
    (11, 'in', 5, 'Initial warehouse stock', now() - interval '4 days'),
    (12, 'in', 14, 'Initial warehouse stock', now() - interval '4 days'),
    (13, 'in', 3, 'Discontinued batch', now() - interval '14 days');

INSERT INTO sales_orders (customer, status, total, created_at) VALUES
    ('PT Maju Jaya', 'CREATED', 4360000, now() - interval '2 days'),
    ('CV Berkah Abadi', 'CREATED', 382500, now() - interval '1 day');

INSERT INTO sales_order_items (order_id, sku, qty, unit_price) VALUES
    (1, 'KRT-A4-80', 30, 54000),
    (1, 'TNR-HP-85A', 4, 685000),
    (2, 'KRD-40X30', 15, 9500),
    (2, 'LBL-THM-100', 5, 48000);

INSERT INTO sales_orders (customer, status, total, created_at, cancelled_at) VALUES
    ('Toko Sumber Rezeki', 'CANCELLED', 145000, now() - interval '3 days', now() - interval '2 days');

INSERT INTO sales_order_items (order_id, sku, qty, unit_price) VALUES
    (3, 'LAK-OPP-48', 10, 14500);
