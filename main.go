package main

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Item struct {
	ID        bson.ObjectID `bson:"_id,omitempty"`
	Name      string        `bson:"name"`
	DateAdded string        `bson:"dateAdded"`
	Quantity  int           `bson:"quantity"`
	UnitType  string        `bson:"unitType"`
	Restock   bool          `bson:"restock"`
}

var templates = template.Must(template.ParseGlob("templates/*.html"))

var mongoClient *mongo.Client
var itemCollection *mongo.Collection

func connectMongo() error {
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://mongo:27017"
	}

	dbName := os.Getenv("MONGO_DATABASE")
	if dbName == "" {
		dbName = "grocery_inventory"
	}

	collectionName := os.Getenv("MONGO_COLLECTION")
	if collectionName == "" {
		collectionName = "inventory_items"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return err
	}

	if err := client.Ping(ctx, nil); err != nil {
		return err
	}

	mongoClient = client
	itemCollection = client.Database(dbName).Collection(collectionName)
	return nil
}

func getAllItems(ctx context.Context) ([]Item, error) {
	cursor, err := itemCollection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var results []Item
	for cursor.Next(ctx) {
		var item Item
		if err := cursor.Decode(&item); err != nil {
			return nil, err
		}
		results = append(results, item)
	}

	return results, cursor.Err()
}

func getItemByID(ctx context.Context, idHex string) (*Item, error) {
	id, err := bson.ObjectIDFromHex(idHex)
	if err != nil {
		return nil, err
	}

	var item Item
	err = itemCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&item)
	if err != nil {
		return nil, err
	}

	return &item, nil
}

func createItem(ctx context.Context, item Item) error {
	_, err := itemCollection.InsertOne(ctx, item)
	return err
}

func updateItem(ctx context.Context, idHex string, item Item) error {
	id, err := bson.ObjectIDFromHex(idHex)
	if err != nil {
		return err
	}

	update := bson.M{
		"$set": bson.M{
			"name":      item.Name,
			"dateAdded": item.DateAdded,
			"quantity":  item.Quantity,
			"unitType":  item.UnitType,
			"restock":   item.Restock,
		},
	}

	_, err = itemCollection.UpdateByID(ctx, id, update)
	return err
}

func deleteItem(ctx context.Context, idHex string) error {
	id, err := bson.ObjectIDFromHex(idHex)
	if err != nil {
		return err
	}

	_, err = itemCollection.DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	items, err := getAllItems(ctx)
	if err != nil {
		http.Error(w, "Failed to load items", http.StatusInternalServerError)
		log.Printf("Error loading items: %v", err)
		return
	}

	data := struct {
		Items []Item
	}{
		Items: items,
	}

	err = templates.ExecuteTemplate(w, "home.html", data)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		log.Printf("Error executing template: %v", err)
	}
}

func addItemHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		err := templates.ExecuteTemplate(w, "add-item.html", nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			log.Printf("Error executing template: %v", err)
		}

	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Unable to parse form", http.StatusBadRequest)
			return
		}

		quantity, err := strconv.Atoi(r.FormValue("item-quantity"))
		if err != nil {
			http.Error(w, "Quantity must be a number", http.StatusBadRequest)
			return
		}

		item := Item{
			Name:      r.FormValue("item-name"),
			DateAdded: r.FormValue("item-date"),
			Quantity:  quantity,
			UnitType:  r.FormValue("item-unit"),
			Restock:   false,
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := createItem(ctx, item); err != nil {
			http.Error(w, "Failed to create item", http.StatusInternalServerError)
			log.Printf("Create item error: %v", err)
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func editItemHandler(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "Missing item ID", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		item, err := getItemByID(ctx, id)
		if err != nil {
			http.Error(w, "Item not found", http.StatusNotFound)
			log.Printf("Get item error: %v", err)
			return
		}

		err = templates.ExecuteTemplate(w, "edit-item.html", item)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			log.Printf("Error executing template: %v", err)
		}

	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Unable to parse form", http.StatusBadRequest)
			return
		}

		quantity, err := strconv.Atoi(r.FormValue("item-quantity"))
		if err != nil {
			http.Error(w, "Quantity must be a number", http.StatusBadRequest)
			return
		}

		item := Item{
			Name:      r.FormValue("item-name"),
			DateAdded: r.FormValue("item-date"),
			Quantity:  quantity,
			UnitType:  r.FormValue("item-unit"),
			Restock:   r.FormValue("item-restock") == "on",
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := updateItem(ctx, id, item); err != nil {
			http.Error(w, "Failed to update item", http.StatusInternalServerError)
			log.Printf("Update item error: %v", err)
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func deleteItemHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "Missing item ID", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := deleteItem(ctx, id); err != nil {
		http.Error(w, "Failed to delete item", http.StatusInternalServerError)
		log.Printf("Delete item error: %v", err)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func aboutHandler(w http.ResponseWriter, r *http.Request) {
	err := templates.ExecuteTemplate(w, "about.html", nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		log.Printf("Error executing template: %v", err)
	}
}

func main() {
	if err := connectMongo(); err != nil {
		log.Fatalf("Mongo connection failed: %v", err)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/", homeHandler)
	mux.HandleFunc("/add-item", addItemHandler)
	mux.HandleFunc("/edit-item", editItemHandler)
	mux.HandleFunc("/delete-item", deleteItemHandler)
	mux.HandleFunc("/about", aboutHandler)

	fmt.Println("Server Live on port :8000...")
	log.Fatal(http.ListenAndServe(":8000", mux))
}