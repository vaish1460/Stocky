BEGIN;
INSERT INTO users(id,name) VALUES (101,'Asha'),(102,'Ravi'),(103,'Mira');
INSERT INTO stocks(id,symbol,company_name,status) VALUES
 (1,'RELIANCE','Reliance Industries','ACTIVE'),(2,'TCS','Tata Consultancy Services','ACTIVE'),(3,'INFY','Infosys','ACTIVE');
-- Mock daily observations at IST midnight, including today.
INSERT INTO stock_prices(stock_id,price,price_at)
SELECT id,(ARRAY[1450,3900,1600])[id]+offset_day*2,
 (((now() AT TIME ZONE 'Asia/Kolkata')::date-offset_day)::timestamp AT TIME ZONE 'Asia/Kolkata')
FROM stocks CROSS JOIN generate_series(0,7) offset_day;
COMMIT;
